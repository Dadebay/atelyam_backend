from django.db import models

from mobile.models import Account
from notifications.notification import send_notification


# Create your models here.
class Devices(models.Model):
    device = models.TextField(blank=True, null=True, verbose_name="DeviceID")
    account = models.ForeignKey(Account, on_delete=models.CASCADE, blank=True, null=True, verbose_name="Ulanyjy")
    platform = models.CharField(max_length=16, blank=True, default='')
    model = models.CharField(max_length=128, blank=True, default='')
    os_version = models.CharField(max_length=64, blank=True, default='')
    last_registered_at = models.DateTimeField(null=True, blank=True)


class Notification(models.Model):
    title = models.CharField(max_length=255)
    body = models.TextField()
    send = models.BooleanField(default=False)

    def __str__(self):
        return self.title

from django.db.models.signals import post_save
from django.dispatch import receiver
@receiver(post_save, sender=Notification)
def send_notification_on_save(sender, instance, created, **kwargs):
    if created:
        tokens = Devices.objects.all()
        toks = tokens.values_list('device', flat=True)

        registration_ids = list(toks)
        try:
            send_notification(registration_ids=registration_ids, title=instance.title, body=instance.body)
            instance.send = True
            dat = []

            instance.save(update_fields=['send'])
        except Exception as e:
            # Log error or handle accordingly
            print(f"Error sending notification: {e}")
