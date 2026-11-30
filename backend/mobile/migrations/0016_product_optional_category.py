from django.db import migrations, models
import django.db.models.deletion


def restore_required_categories(apps, schema_editor):
    product = apps.get_model('mobile', 'Product')
    category = apps.get_model('mobile', 'CategoryTitle')
    database = schema_editor.connection.alias
    if not product.objects.using(database).filter(category_id__isnull=True).exists():
        return
    fallback = category.objects.using(database).filter(show_on_home=False).order_by('id').first()
    if fallback is None:
        fallback = category.objects.using(database).create(name='Uncategorized', show_on_home=False)
    product.objects.using(database).filter(category_id__isnull=True).update(category_id=fallback.id)


class Migration(migrations.Migration):
    dependencies = [('mobile', '0015_banner_targets_featured_order')]

    operations = [
        migrations.AlterField(
            model_name='product',
            name='category',
            field=models.ForeignKey(to='mobile.categorytitle', on_delete=django.db.models.deletion.SET_NULL, null=True, blank=True),
        ),
        migrations.RunPython(migrations.RunPython.noop, restore_required_categories),
    ]
