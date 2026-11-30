from django.conf import settings
from django.db import migrations, models
import django.db.models.deletion


class Migration(migrations.Migration):
    dependencies = [('mobile', '0020_visit_event')]
    operations = [
        migrations.AlterField(model_name='visitevent', name='user', field=models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.CASCADE, to=settings.AUTH_USER_MODEL)),
        migrations.AddField(model_name='visitevent', name='visitor_id', field=models.UUIDField(blank=True, null=True)),
        migrations.AddConstraint(model_name='visitevent', constraint=models.UniqueConstraint(fields=('visitor_id', 'event_id'), name='mobile_visit_device_event_key')),
        migrations.AddConstraint(model_name='visitevent', constraint=models.CheckConstraint(condition=models.Q(user__isnull=False) | models.Q(visitor_id__isnull=False), name='mobile_visit_identity_required')),
    ]
