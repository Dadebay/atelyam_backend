from django.db import migrations, models
import django.db.models.deletion


class Migration(migrations.Migration):
    dependencies = [('mobile', '0016_product_optional_category')]

    operations = [
        migrations.CreateModel(
            name='DiscoveryFeedSettings',
            fields=[
                ('id', models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name='ID')),
                ('mode', models.CharField(choices=[('random', 'Random'), ('only', 'Only business'), ('boost', 'Boost business')], default='random', max_length=16)),
                ('expires_at', models.DateTimeField(blank=True, null=True)),
                ('business', models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.SET_NULL, to='mobile.categoryuser')),
            ],
        ),
    ]
