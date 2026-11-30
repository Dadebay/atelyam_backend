import json
from io import StringIO
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch

from PIL import Image
from django.contrib.auth.models import User
from django.core.management import call_command
from django.core.management.base import CommandError
from django.test import TestCase, override_settings

from mobile.models import Account, CategoryTitle, CategoryUser, Hashtags, Product, ProductImport


class InstagramImportTests(TestCase):
    def setUp(self):
        self.temp = TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.settings_override = override_settings(MEDIA_ROOT=self.root / 'media')
        self.settings_override.enable()
        self.addCleanup(self.settings_override.disable)
        user = User.objects.create_user('import-test')
        account = Account.objects.create(user=user, user_name='Test merchant')
        self.business = CategoryUser.objects.create(user=account, instagram='@test_merchant')
        self.category = CategoryTitle.objects.create(name='Fabric')
        self.hashtag = Hashtags.objects.create(name='Fabric')

    def manifest(self, count=1, offset=0):
        rows = []
        for i in range(offset, offset + count):
            Image.new('RGB', (800, 600), (i * 20, 60, 100)).save(self.root / f'{i}.jpg')
            rows.append(dict(source_url=f'https://www.instagram.com/test_merchant/p/post{i}/',
                business_id=self.business.pk, hashtag_id=self.hashtag.pk, category_id=self.category.pk,
                name=f'Fabric {i}', price='37.00' if i else None,
                observed_at='2026-11-28', image_path=f'{i}.jpg'))
        path = self.root / 'manifest.json'
        path.write_text(json.dumps(dict(week_start='2026-11-23', products=rows)))
        return path

    def run_import(self, path, commit=False):
        call_command('import_instagram_products', str(path), commit=commit, stdout=StringIO())

    def test_dry_run_then_idempotent_import_preserves_owner_source_and_webp(self):
        path = self.manifest()
        self.run_import(path)
        self.assertFalse(Product.objects.exists())
        self.assertFalse((self.root / 'media').exists())
        with patch('mobile.models.send_notification') as notification:
            self.run_import(path, True)
            self.run_import(path, True)
        notification.assert_not_called()
        product = Product.objects.get()
        self.assertEqual(product.business_id, self.business.pk)
        self.assertEqual(product.user_id, self.business.user_id)
        self.assertTrue(product.pending)
        self.assertFalse(product.import_source.price_known)
        self.assertIn('https://www.instagram.com/p/post0/', product.description)
        with Image.open(product.img.path) as image:
            self.assertEqual(image.format, 'WEBP')
        self.assertEqual(ProductImport.objects.count(), 1)

    def test_category_limit_rolls_back_entire_batch_and_new_files(self):
        with self.assertRaisesMessage(CommandError, 'already has 5 imports'):
            self.run_import(self.manifest(6), True)
        self.assertFalse(Product.objects.exists())
        self.assertFalse(ProductImport.objects.exists())
        self.assertEqual(list((self.root / 'media').rglob('*.webp')), [])

    def test_rejects_a_different_instagram_merchant_before_writing(self):
        self.business.instagram = '@someone_else'
        self.business.save(update_fields=['instagram'])
        with self.assertRaisesMessage(CommandError, 'does not match'):
            self.run_import(self.manifest(), True)
        self.assertFalse(Product.objects.exists())

    def test_initial_fill_accepts_seven_but_rejects_an_eighth(self):
        call_command('import_instagram_products', str(self.manifest(7)), commit=True,
                     per_category_limit=7, stdout=StringIO())
        self.assertEqual(ProductImport.objects.count(), 7)
        with self.assertRaisesMessage(CommandError, 'already has 7 imports'):
            call_command('import_instagram_products', str(self.manifest(1, offset=7)),
                         commit=True, per_category_limit=7, stdout=StringIO())
        self.assertEqual(ProductImport.objects.count(), 7)
