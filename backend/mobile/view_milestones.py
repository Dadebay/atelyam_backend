import logging
from threading import Thread

from django.db.models import Sum

from mobile.models import Account, Product
from notifications.models import Devices
from notifications.notification import send_notification

logger = logging.getLogger(__name__)

VIEW_MILESTONES = (1000, 5000, 10000)


def notify_view_milestone(account):
    """Push the owner once per milestone of their total product views (the total shown in the app)."""
    if account.view_milestone >= VIEW_MILESTONES[-1]:
        return
    total = Product.objects.filter(user=account).aggregate(total=Sum('viewcount'))['total'] or 0
    reached = max((step for step in VIEW_MILESTONES if step <= total), default=0)
    # The conditional update lets only one of several simultaneous views send the push.
    if not Account.objects.filter(pk=account.pk, view_milestone__lt=reached).update(view_milestone=reached):
        return
    tokens = list(Devices.objects.filter(account=account).exclude(device__isnull=True).exclude(device='')
                  .values_list('device', flat=True).distinct())
    if tokens:
        # The visitor who opened the product must not wait for Firebase.
        Thread(target=_send, args=(account.pk, tokens, reached), daemon=True).start()


def _send(account_id, tokens, reached):
    count = f'{reached:,}'.replace(',', ' ')
    try:
        send_notification(
            registration_ids=tokens,
            title=f'Harytlaryňyz {count} gezek görüldi! 🎉',
            body='Harytlaryňyza isleg artýar. Täze harytlar goşup, has köp müşderä ýetiň.',
        )
    except Exception:
        logger.exception('View milestone push failed for account %s', account_id)
