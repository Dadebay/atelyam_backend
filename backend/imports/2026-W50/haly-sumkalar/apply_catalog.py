"""Import reviewed TMCARS carpet-bag listings into the catalog."""
import argparse
import hashlib
import json
import os
import sys
from collections import Counter
from datetime import date, timedelta
from io import BytesIO
from pathlib import Path

os.environ.setdefault("DJANGO_SETTINGS_MODULE", "app.deploy_settings")
import django
django.setup()

from PIL import Image, ImageOps
from django.conf import settings
from django.contrib.auth.models import User
from django.db import connection, transaction
from mobile.models import Account, CategoryTitle, CategoryUser, Hashtags, Images, Product, ProductImport

ROOT = Path(__file__).resolve().parent


def load_rows(manifest_path, limit):
    manifest = json.loads(manifest_path.read_text())
    week = date.fromisoformat(manifest["week_start"])
    observed = date.fromisoformat(manifest["observed_at"])
    if week.weekday() != 0 or not week <= observed < week + timedelta(days=7):
        raise ValueError("Invalid batch week or observation date")
    rows = manifest["items"]
    if not rows or len(rows) > limit:
        raise ValueError(f"This import is limited to {limit} products in its category")
    if len({item["source"] for item in rows}) != len(rows):
        raise ValueError("Duplicate source URL in manifest")
    if len({item["id"] for item in rows}) != len(rows):
        raise ValueError("Duplicate listing ID in manifest")
    prepared = []
    for item in rows:
        raw_path = (ROOT / item["raw_image_path"]).resolve()
        if ROOT not in raw_path.parents or raw_path.stat().st_size > 20 * 1024 * 1024:
            raise ValueError(f"Invalid image path/size for {item['id']}")
        with Image.open(raw_path) as source:
            if source.width * source.height > 40_000_000:
                raise ValueError(f"Image exceeds 40 megapixels for {item['id']}")
            image = ImageOps.exif_transpose(source).convert("RGB")
            if min(image.size) < 300:
                raise ValueError(f"Image is too small for {item['id']}")
            digest = hashlib.sha256(str(image.size).encode() + image.tobytes()).hexdigest()
            image.thumbnail((1600, 1600), Image.Resampling.LANCZOS)
            output = BytesIO()
            image.save(output, format="WEBP", quality=82, method=6)
        if digest != item["image_sha256"]:
            raise ValueError(f"Image checksum changed for {item['id']}")
        prepared.append({**item, "digest": digest, "data": output.getvalue(), "observed": observed, "week": week})
    return manifest, prepared


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--manifest", type=Path, default=ROOT / "products.json")
    parser.add_argument("--per-category-limit", type=int, default=5)
    parser.add_argument("--approve", action="store_true", help="Publish imported products immediately")
    parser.add_argument("--commit", action="store_true", help="Write the category and products")
    args = parser.parse_args()
    if args.per_category_limit < 1:
        parser.error("--per-category-limit must be positive")
    manifest_path = args.manifest.resolve()
    if ROOT not in manifest_path.parents:
        parser.error("--manifest must be inside the catalog import directory")
    manifest, prepared = load_rows(manifest_path, args.per_category_limit)
    category_title = CategoryTitle.objects.get(pk=manifest.get("category_title_id", 8))
    existing_category = Hashtags.objects.filter(name__iexact=manifest["category"]["name"]).first()
    source_urls = [row["source"] for row in prepared]
    existing_sources = set(ProductImport.objects.filter(source_url__in=source_urls).values_list("source_url", flat=True))
    if existing_category and not existing_category.show_on_categories:
        print(json.dumps({"error": "A same-name hidden category already exists"}))
        return 2
    planned = [row for row in prepared if row["source"] not in existing_sources]
    if len({row["digest"] for row in planned}) != len(planned):
        raise ValueError("Repeated product image in import batch")
    current_week = ProductImport.objects.filter(week_start=prepared[0]["week"], product__hashtag=existing_category).count() if existing_category else 0
    if current_week + len(planned) > args.per_category_limit:
        raise ValueError(f"Weekly category limit of {args.per_category_limit} would be exceeded")
    duplicate_hashes = set(ProductImport.objects.values_list("image_sha256", flat=True))
    planned = [row for row in planned if row["digest"] not in duplicate_hashes]
    report = {"committed": args.commit, "approved_on_import": args.approve, "category": manifest["category"]["name"],
              "existing_category_id": existing_category.pk if existing_category else None,
              "validated": len(prepared), "duplicates_skipped": len(prepared) - len(planned),
              "planned": [{"listing_id": row["id"], "name": row["name"], "price_tmt": row["price"],
                           "image_webp_bytes": len(row["data"])} for row in planned]}
    if not args.commit:
        print(json.dumps(report, ensure_ascii=False))
        return 0

    written = []
    created = []
    try:
        with transaction.atomic():
            with connection.cursor() as cursor:
                cursor.execute("SELECT pg_advisory_xact_lock(%s)", [816491725])
            category, _ = Hashtags.objects.get_or_create(
                name__iexact=manifest["category"]["name"],
                defaults={"name": manifest["category"]["name"], "place": (Hashtags.objects.order_by("-place").values_list("place", flat=True).first() or 0) + 1, "show_on_categories": True},
            )
            for field in ("name_en", "name_ru", "name_tr", "name_uz", "name_ch"):
                value = manifest["category"].get(field)
                if value:
                    setattr(category, field, value)
            category.show_on_categories = True
            category.save()
            existing_sources = set(ProductImport.objects.filter(source_url__in=source_urls).values_list("source_url", flat=True))
            seen_hashes = set(ProductImport.objects.values_list("image_sha256", flat=True))
            week_count = ProductImport.objects.filter(week_start=prepared[0]["week"], product__hashtag=category).count()
            for row in prepared:
                if row["source"] in existing_sources or row["digest"] in seen_hashes:
                    continue
                if week_count >= args.per_category_limit:
                    raise ValueError(f"Weekly category limit of {args.per_category_limit} would be exceeded")
                username = f"tmcars-{manifest.get('account_prefix', 'haly')}-source-{row['id']}"
                user = User.objects.filter(username=username).first()
                if user is None:
                    user = User(username=username, is_active=False, is_staff=False, is_superuser=False)
                    user.set_unusable_password()
                    user.save()
                    Account.objects.create(user=user, user_name=f"TMCARS source listing {row['id']}")
                account = Account.objects.get(user=user)
                business = CategoryUser.objects.filter(user=account).first()
                if business is None:
                    business = CategoryUser.objects.create(
                        user=account,
                        businessName=f"TMCARS listing #{row['id']} — seller unverified",
                        description=("Admin managed import draft. The original listing is on TMCARS; seller ownership, "
                                     "current stock and Atelyam membership have not been verified. Source: " + row["source"]),
                        website=row["source"],
                    )
                description = row["description"].strip()
                description += (f"\n\nÇeşme: {row['source']}\nMaglumat barlanan senesi: {row['observed'].isoformat()}."
                                "\nSatyjynyň Atelyam bilen baglanyşygy tassyklanmady; elýeterliligi we bahany çeşmedäki satyjy bilen tassyklaň.")
                relative = f"products/imported/{row['digest']}.webp"
                target = Path(settings.MEDIA_ROOT) / relative
                target.parent.mkdir(parents=True, exist_ok=True)
                if not target.exists():
                    with target.open("xb") as stream:
                        stream.write(row["data"])
                    written.append(target)
                product = Product.objects.bulk_create([Product(
                    user=account, business=business, category=category_title, hashtag=category,
                    name=row["name"], price=row["price"], description=description,
                    img=relative, pending=not args.approve,
                )])[0]
                Images.objects.create(product=product)
                ProductImport.objects.create(
                    product=product, source_url=row["source"], image_sha256=row["digest"],
                    week_start=row["week"], observed_at=row["observed"], price_known=True,
                )
                created.append({"product_id": product.pk, "listing_id": row["id"], "image": relative})
                week_count += 1
                seen_hashes.add(row["digest"])
            category.count = Product.objects.filter(hashtag=category).count()
            category.save(update_fields=["count"])
        report.update({"category_id": category.pk, "created": created, "category_count": category.count,
                       "all_pending_review": not args.approve, "business_profiles_unverified": len(created)})
        print(json.dumps(report, ensure_ascii=False))
        return 0
    except Exception:
        for path in written:
            path.unlink(missing_ok=True)
        raise


if __name__ == "__main__":
    sys.exit(main())
