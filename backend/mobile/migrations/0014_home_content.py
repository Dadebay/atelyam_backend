from django.db import migrations, models


class Migration(migrations.Migration):
    dependencies = [('mobile', '0013_product_business')]

    operations = [
        migrations.AddField(
            model_name='banners',
            name='place',
            field=models.IntegerField(default=0),
        ),
        migrations.AddField(
            model_name='banners',
            name='show_on_home',
            field=models.BooleanField(default=True),
        ),
        migrations.AddField(
            model_name='categorytitle',
            name='show_on_home',
            field=models.BooleanField(default=True),
        ),
    ]
