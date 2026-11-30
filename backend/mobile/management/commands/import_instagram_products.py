"""Import reviewed local image files; collection happens through public browser pages."""
import hashlib
import json
import re
from collections import Counter
from datetime import date, timedelta
from decimal import Decimal, InvalidOperation
from io import BytesIO
from pathlib import Path
from urllib.parse import urlparse

from PIL import Image, ImageOps
from django.conf import settings
from django.core.management.base import BaseCommand, CommandError
from django.db import connection, transaction

from mobile.models import CategoryTitle, CategoryUser, Hashtags, Images, Product, ProductImport


def instagram_handle(value):
    value = value.strip().rstrip('/')
    if value.startswith(('https://', 'http://')):
        parsed = urlparse(value)
        if parsed.hostname not in ('www.instagram.com', 'instagram.com'):
            return ''
        value = parsed.path.strip('/')
    return value.lstrip('@').lower()


def prepare(row, base):
    parsed = urlparse(row['source_url'])
    match = re.fullmatch(r'/([A-Za-z0-9_.]+)/(p|reel)/([A-Za-z0-9_-]+)/?', parsed.path)
    if parsed.scheme != 'https' or parsed.hostname not in ('www.instagram.com', 'instagram.com') or not match:
        raise ValueError('Use the observed merchant Instagram post URL including its username')
    handle, kind, shortcode = match.groups()
    business = CategoryUser.objects.get(pk=row['business_id'])
    if instagram_handle(business.instagram or '') != handle.lower():
        raise ValueError('Instagram account does not match the selected business')
    hashtag = Hashtags.objects.get(pk=row['hashtag_id'], show_on_categories=True)
    category = CategoryTitle.objects.get(pk=row['category_id'])
    name = row['name'].strip()
    if not name or len(name) > 255:
        raise ValueError('Product name must contain 1–255 characters')
    observed = date.fromisoformat(row['observed_at'])
    price = Decimal(str(row['price'])) if row.get('price') is not None else Decimal('0')
    if not price.is_finite() or price < 0 or price >= 100000000 or price.as_tuple().exponent < -2:
        raise ValueError('Invalid TMT price')
    image_path = (base / row['image_path']).resolve()
    if image_path.stat().st_size > 20 * 1024 * 1024:
        raise ValueError('Image exceeds 20 MB')
    with Image.open(image_path) as original:
        if original.width * original.height > 40000000:
            raise ValueError('Image exceeds 40 megapixels')
        image = ImageOps.exif_transpose(original).convert('RGB')
        if min(image.size) < 300:
            raise ValueError('Image is too small')
        digest = hashlib.sha256(str(image.size).encode() + image.tobytes()).hexdigest()
        image.thumbnail((1600, 1600), Image.Resampling.LANCZOS)
        output = BytesIO()
        image.save(output, format='WEBP', quality=82, method=6)
    source_url = f'https://www.instagram.com/p/{shortcode}/'
    description = row.get('description', '').strip()
    if row.get('price') is None:
        description += '\nBahasy görkezilmedik. Bahany satyjydan soraň.'
    description += f'\nInstagram çeşmesi: @{handle}\n{source_url}\nMaglumat barlanan senesi: {observed.isoformat()}.'
    return dict(business=business, hashtag=hashtag, category=category, name=name,
                price=price, description=description.strip(), observed=observed,
                source_url=source_url, digest=digest, data=output.getvalue(),
                price_known=row.get('price') is not None)


class Command(BaseCommand):
    help = 'Import real merchant products as pending review, with WebP images and source deduplication.'

    def add_arguments(self, parser):
        parser.add_argument('manifest')
        parser.add_argument('--commit', action='store_true', help='Save validated products; default only validates.')
        parser.add_argument('--per-category-limit', type=int, default=5,
                            help='Weekly category limit (use 7 for the initial catalogue fill).')

    def handle(self, *args, **options):
        path = Path(options['manifest']).resolve()
        limit = options['per_category_limit']
        if not 1 <= limit <= 20:
            raise CommandError('per-category-limit must be between 1 and 20')
        try:
            manifest = json.loads(path.read_text())
            week = date.fromisoformat(manifest['week_start'])
            if week.weekday() != 0:
                raise ValueError('week_start must be a Monday')
            rows = manifest['products']
            if not rows or len(rows) > max(65, limit * Hashtags.objects.filter(show_on_categories=True).count()):
                raise ValueError('Batch exceeds the visible category quota')
            prepared = [prepare(row, path.parent) for row in rows]
            if any(not week <= item['observed'] < week + timedelta(days=7) for item in prepared):
                raise ValueError('Observation date must belong to the batch week')
        except (KeyError, ValueError, OSError, InvalidOperation, CategoryUser.DoesNotExist,
                Hashtags.DoesNotExist, CategoryTitle.DoesNotExist) as error:
            raise CommandError(str(error)) from error
        written = []
        imported = []
        skipped = 0
        try:
            with transaction.atomic():
                # Serialize the entire quota/deduplication/write operation across weekly runners.
                with connection.cursor() as cursor:
                    cursor.execute('SELECT pg_advisory_xact_lock(%s)', [816491725])
                counts = Counter(ProductImport.objects.filter(week_start=week).values_list('product__hashtag_id', flat=True))
                seen_urls = set(ProductImport.objects.values_list('source_url', flat=True))
                seen_images = set(ProductImport.objects.values_list('image_sha256', flat=True))
                for item in prepared:
                    if item['source_url'] in seen_urls or item['digest'] in seen_images:
                        skipped += 1
                        continue
                    hashtag_id = item['hashtag'].pk
                    if counts[hashtag_id] >= limit:
                        raise CommandError(f'Category {hashtag_id} already has {limit} imports for {week}')
                    counts[hashtag_id] += 1
                    seen_urls.add(item['source_url'])
                    seen_images.add(item['digest'])
                    if not options['commit']:
                        continue
                    relative = f"products/imported/{item['digest']}.webp"
                    target = Path(settings.MEDIA_ROOT) / relative
                    target.parent.mkdir(parents=True, exist_ok=True)
                    if not target.exists():
                        with target.open('xb') as stream:
                            stream.write(item['data'])
                        written.append(target)
                    # Product.save sends push notifications. Bulk insertion deliberately avoids that side effect.
                    product = Product.objects.bulk_create([Product(
                        user=item['business'].user, business=item['business'], category=item['category'],
                        hashtag=item['hashtag'], name=item['name'], price=item['price'],
                        description=item['description'], img=relative, pending=True,
                    )])[0]
                    Images.objects.create(product=product)
                    ProductImport.objects.create(product=product, source_url=item['source_url'],
                        image_sha256=item['digest'], week_start=week, observed_at=item['observed'],
                        price_known=item['price_known'])
                    imported.append(product.pk)
                if options['commit']:
                    for hashtag_id in counts:
                        Hashtags.objects.filter(pk=hashtag_id).update(count=Product.objects.filter(hashtag_id=hashtag_id).count())
        except Exception:
            for target in written:
                target.unlink(missing_ok=True)
            raise
        self.stdout.write(json.dumps({'committed': options['commit'], 'validated': len(prepared),
            'duplicates_skipped': skipped, 'created_ids': imported}, ensure_ascii=False))
