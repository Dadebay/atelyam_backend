import hashlib
import random
from zoneinfo import ZoneInfo

from django.utils import timezone

from mobile.models import DiscoveryFeedSettings, Product


def discovery_seed(request):
    supplied = request.query_params.get('seed')
    if supplied is not None:
        if not supplied.isdecimal() or len(supplied) > 10:
            raise ValueError('invalid seed')
        return int(supplied)
    # Older app builds do not send a seed. Keep their pages in a stable order per day.
    today = timezone.now().astimezone(ZoneInfo('Asia/Ashgabat')).date()
    identity = f"{today}:{request.META.get('REMOTE_ADDR', '')}:{request.META.get('HTTP_USER_AGENT', '')}"
    return int.from_bytes(hashlib.blake2s(identity.encode(), digest_size=4).digest(), 'big')


def ordered_discovery_ids(seed):
    products = list(Product.objects.filter(pending=False).values_list('id', 'business_id'))
    settings = DiscoveryFeedSettings.objects.select_related('business').filter(pk=1).first()
    business_id = None
    if settings and settings.mode in ('only', 'boost') and settings.expires_at and settings.expires_at > timezone.now() and settings.business and settings.business.status == 'active':
        business_id = settings.business_id

    rng = random.Random(seed)
    if business_id is None:
        ids = [product_id for product_id, _ in products]
        rng.shuffle(ids)
        return ids

    selected = [product_id for product_id, owner_id in products if owner_id == business_id]
    if not selected:
        ids = [product_id for product_id, _ in products]
        rng.shuffle(ids)
        return ids
    rng.shuffle(selected)
    if settings.mode == 'only':
        return selected

    others = [product_id for product_id, owner_id in products if owner_id != business_id]
    rng.shuffle(others)
    mixed = []
    while selected and others:
        for _ in range(2):
            if selected:
                mixed.append(selected.pop())
        mixed.append(others.pop())
    mixed.extend(selected)
    mixed.extend(others)
    return mixed
