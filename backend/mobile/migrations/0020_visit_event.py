from django.conf import settings
from django.db import migrations, models
import django.db.models.deletion


class Migration(migrations.Migration):
    dependencies = [('mobile', '0019_product_import_source'), migrations.swappable_dependency(settings.AUTH_USER_MODEL)]

    operations = [
        migrations.CreateModel(
            name='VisitEvent',
            fields=[
                ('id', models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name='ID')),
                ('event_id', models.UUIDField()),
                ('kind', models.CharField(choices=[('product', 'Product'), ('business', 'Business'), ('category', 'Product category'), ('business_category', 'Business type')], max_length=24)),
                ('target_id', models.PositiveBigIntegerField()),
                ('occurred_at', models.DateTimeField()),
                ('received_at', models.DateTimeField(auto_now_add=True)),
                ('user', models.ForeignKey(on_delete=django.db.models.deletion.CASCADE, to=settings.AUTH_USER_MODEL)),
            ],
            options={
                'indexes': [models.Index(fields=['occurred_at', 'kind'], name='mobile_visit_time_kind_idx'), models.Index(fields=['kind', 'target_id', 'occurred_at'], name='mobile_visit_target_time_idx')],
                'constraints': [models.UniqueConstraint(fields=('user', 'event_id'), name='mobile_visit_user_event_key')],
            },
        ),
    ]
