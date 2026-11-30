import django.db.models.deletion
from django.db import migrations, models


BACKFILL = '''
INSERT INTO mobile_categoryuser
    (user_id, "businessName", description, created, popular, status)
SELECT a.id, a.user_name, '', MIN(p.created), false,
       CASE WHEN BOOL_OR(p.pending IS FALSE) THEN 'active' ELSE 'pending' END
FROM mobile_account a
JOIN mobile_product p ON p.user_id = a.id
WHERE NOT EXISTS (SELECT 1 FROM mobile_categoryuser b WHERE b.user_id = a.id)
GROUP BY a.id, a.user_name;

UPDATE mobile_product p
SET business_id = b.id
FROM mobile_categoryuser b
WHERE p.user_id = b.user_id AND p.business_id IS NULL
  AND (SELECT COUNT(*) FROM mobile_categoryuser other WHERE other.user_id = p.user_id) = 1;

UPDATE mobile_product p
SET business_id = b.id
FROM mobile_categoryuser b
JOIN mobile_account a ON a.id = b.user_id
WHERE p.user_id = b.user_id AND p.business_id IS NULL
  AND lower(trim(b."businessName")) = lower(trim(a.user_name))
  AND (SELECT COUNT(*) FROM mobile_categoryuser other
       WHERE other.user_id = p.user_id
         AND lower(trim(other."businessName")) = lower(trim(a.user_name))) = 1;
'''


class Migration(migrations.Migration):
    dependencies = [('mobile', '0012_productinteraction')]

    operations = [
        migrations.AddField(
            model_name='product',
            name='business',
            field=models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.PROTECT,
                                    related_name='products', to='mobile.categoryuser'),
        ),
        migrations.RunSQL(BACKFILL, reverse_sql=migrations.RunSQL.noop),
    ]
