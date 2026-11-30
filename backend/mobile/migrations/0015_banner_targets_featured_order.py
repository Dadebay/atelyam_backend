from django.db import migrations, models
import django.db.models.deletion


def number_existing_featured(apps, schema_editor):
    business = apps.get_model('mobile', 'CategoryUser')
    ids = business.objects.using(schema_editor.connection.alias).filter(popular=True).order_by('id').values_list('id', flat=True)
    for place, business_id in enumerate(ids, 1):
        business.objects.using(schema_editor.connection.alias).filter(id=business_id).update(featured_place=place)


class Migration(migrations.Migration):
    dependencies = [('mobile', '0014_home_content')]

    operations = [
        migrations.AddField(
            model_name='categoryuser',
            name='featured_place',
            field=models.PositiveIntegerField(default=0),
        ),
        migrations.AddField(
            model_name='banners',
            name='target_product',
            field=models.ForeignKey(to='mobile.product', on_delete=django.db.models.deletion.SET_NULL, null=True, blank=True, related_name='home_banners'),
        ),
        migrations.AddField(
            model_name='banners',
            name='target_business',
            field=models.ForeignKey(to='mobile.categoryuser', on_delete=django.db.models.deletion.SET_NULL, null=True, blank=True, related_name='home_banners'),
        ),
        migrations.RunPython(number_existing_featured, migrations.RunPython.noop),
        migrations.AddConstraint(
            model_name='banners',
            constraint=models.CheckConstraint(condition=models.Q(target_product__isnull=True) | models.Q(target_business__isnull=True), name='banner_single_target'),
        ),
    ]
