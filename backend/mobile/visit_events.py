from datetime import timedelta
from uuid import UUID

from django.db import IntegrityError, transaction
from django.db.models import Q
from django.utils import timezone
from django.utils.dateparse import parse_datetime
from rest_framework.decorators import api_view, permission_classes
from rest_framework.permissions import AllowAny
from rest_framework.response import Response

from mobile.models import CategoryTitle, CategoryUser, Hashtags, Product, VisitEvent


@api_view(['POST'])
@permission_classes([AllowAny])
def record_visits(request):
    """Idempotent visits; guests use a random installation ID, accounts come only from JWT."""
    events = request.data.get('events') if isinstance(request.data, dict) else None
    if not isinstance(events, list) or not 1 <= len(events) <= 50:
        return Response({'error': 'expected 1 to 50 events'}, status=400)
    now = timezone.now()
    user = request.user if request.user.is_authenticated else None
    targets = {
        'product': Product.objects.filter(pending=False),
        'business': CategoryUser.objects.filter(status='active'),
        'category': Hashtags.objects.filter(show_on_categories=True),
        'business_category': CategoryTitle.objects.filter(show_on_home=True),
    }
    validated = []
    try:
        for event in events:
            if not isinstance(event, dict):
                raise ValueError()
            event_id = UUID(str(event['event_id']))
            visitor_id = UUID(str(event['visitor_id'])) if event.get('visitor_id') else None
            if user is None and visitor_id is None:
                raise ValueError()
            kind, target = event['kind'], event['target_id']
            occurred = parse_datetime(event['occurred_at'])
            if kind not in targets or type(target) is not int or not 0 < target < 2**63:
                raise ValueError()
            if occurred is None or timezone.is_naive(occurred):
                raise ValueError()
            validated.append((event_id, kind, target, occurred, visitor_id))
    except (KeyError, ValueError, TypeError, OverflowError):
        return Response({'error': 'invalid event'}, status=400)

    valid_ids = {kind: set(query.filter(id__in=[row[2] for row in validated if row[1] == kind])
                           .values_list('id', flat=True)) for kind, query in targets.items()}
    accepted = duplicates = ignored = 0
    with transaction.atomic():
        for event_id, kind, target, occurred, visitor_id in validated:
            # Deleted/unpublished targets and expired offline records do not block later events.
            if target not in valid_ids[kind] or not now - timedelta(days=7) <= occurred <= now + timedelta(minutes=5):
                ignored += 1
                continue
            try:
                with transaction.atomic():
                    VisitEvent.objects.create(user=user, visitor_id=visitor_id, event_id=event_id,
                                              kind=kind, target_id=target, occurred_at=min(occurred, now))
                accepted += 1
            except IntegrityError:
                identity = Q(user=user) if user is not None else Q(pk__in=[])
                if visitor_id is not None:
                    identity |= Q(visitor_id=visitor_id)
                if not VisitEvent.objects.filter(identity, event_id=event_id).exists():
                    raise
                duplicates += 1
    return Response({'accepted': accepted, 'duplicates': duplicates, 'ignored': ignored})
