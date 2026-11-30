from django.db import migrations, models


class Migration(migrations.Migration):
    dependencies = [('mobile', '0017_discovery_feed_settings')]

    operations = [
        migrations.AddField(
            model_name='hashtags',
            name='show_on_categories',
            field=models.BooleanField(default=True),
        ),
    ]
