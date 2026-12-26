from django.db import migrations, models
from django.db.models import Sum


def mark_passed_milestones(apps, schema_editor):
    # Accounts already past a milestone must not get a late "just reached" push.
    Account = apps.get_model('mobile', 'Account')
    Product = apps.get_model('mobile', 'Product')
    for row in Product.objects.values('user_id').annotate(total=Sum('viewcount')):
        reached = max((step for step in (1000, 5000, 10000) if step <= row['total']), default=0)
        if reached:
            Account.objects.filter(pk=row['user_id']).update(view_milestone=reached)


class Migration(migrations.Migration):
    dependencies = [('mobile', '0021_visit_guests')]
    operations = [
        migrations.AddField(model_name='account', name='view_milestone', field=models.PositiveIntegerField(db_default=0, default=0)),
        migrations.RunPython(mark_passed_milestones, migrations.RunPython.noop),
    ]
