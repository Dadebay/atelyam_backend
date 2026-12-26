from django.contrib.auth.models import User
from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase, override_settings
from rest_framework.test import APIClient
from rest_framework_simplejwt.tokens import RefreshToken
from PIL import Image
from io import BytesIO
from tempfile import TemporaryDirectory
from unittest.mock import patch
from datetime import timedelta

from django.utils import timezone

from mobile.models import Account, AppSession, CategoryTitle, CategoryUser, DiscoveryFeedSettings, Hashtags, Product, ProductInteraction


class ProductCategoryFeedTests(TestCase):
    def test_mobile_categories_show_only_visible_cards_and_approved_product_counts(self):
        user = User.objects.create_user(username='category-owner', password='test-password')
        account = Account.objects.create(user=user, user_name='Owner')
        first = Hashtags.objects.create(name='First', place=2, count=99)
        second = Hashtags.objects.create(name='Second', place=1, count=99)
        hidden = Hashtags.objects.create(name='Hidden', place=0, show_on_categories=False)
        Product.objects.bulk_create([
            Product(user=account, hashtag=first, name='Approved', price=10, pending=False),
            Product(user=account, hashtag=first, name='Waiting', price=10, pending=True),
            Product(user=account, hashtag=hidden, name='Hidden product', price=10, pending=False),
        ])

        response = APIClient().get('/mobile/hashtags/')

        self.assertEqual(response.status_code, 200)
        self.assertEqual([item['id'] for item in response.json()], [second.id, first.id])
        self.assertEqual([item['count'] for item in response.json()], [0, 1])


class BusinessOwnershipTests(TestCase):
    def setUp(self):
        self.media_dir = TemporaryDirectory()
        self.addCleanup(self.media_dir.cleanup)
        media_settings = override_settings(MEDIA_ROOT=self.media_dir.name)
        media_settings.enable()
        self.addCleanup(media_settings.disable)
        self.user = User.objects.create_user(username='business-phone', password='test-password')
        self.account = Account.objects.create(user=self.user, user_name='Owner')
        self.category = CategoryTitle.objects.create(name='Clothing')
        self.client = APIClient()
        self.client.credentials(HTTP_AUTHORIZATION=f'Bearer {RefreshToken.for_user(self.user).access_token}')

    def create_business(self, name):
        image = BytesIO()
        Image.new('RGB', (2, 2), color='white').save(image, format='PNG')
        response = self.client.post('/mobile/createUser/', {
            'businessName': name, 'businessPhone': '12345', 'description': '',
            'address': 'Address', 'tiktok': '', 'instagram': '', 'youtube': '',
            'website': '', 'lat': '', 'long': '',
            'file': SimpleUploadedFile('logo.png', image.getvalue(), content_type='image/png'),
        }, format='multipart')
        self.assertEqual(response.status_code, 201)
        return CategoryUser.objects.get(user=self.account, businessName=name)

    def test_editing_a_rejected_business_returns_it_to_review(self):
        business = self.create_business('Rejected')
        for before, after in (('inactive', 'pending'), ('pending', 'pending')):
            CategoryUser.objects.filter(id=business.id).update(status=before)
            response = self.client.post('/mobile/updateBusiness/', {
                'business_id': business.id, 'businessName': 'Fixed', 'businessPhone': '',
                'description': '', 'address': '', 'tiktok': '', 'instagram': '',
                'youtube': '', 'website': '', 'lat': '', 'long': '',
            }, format='json')
            self.assertEqual(response.status_code, 200)
            business.refresh_from_db()
            self.assertEqual(business.status, after)

    def test_multiple_businesses_keep_products_and_edits_separate(self):
        first = self.create_business('First')
        second = self.create_business('Second')
        self.assertEqual(len(self.client.get('/mobile/getMyStatus/').json()), 2)
        Product.objects.bulk_create([
            Product(user=self.account, business=first, category=self.category, name='Dress', price=10, pending=False),
        ])

        hashtag = Hashtags.objects.create(name='Dresses')
        image = BytesIO()
        Image.new('RGB', (2, 2), color='white').save(image, format='PNG')
        with patch('mobile.models.send_notification'):
            upload = self.client.post('/mobile/uploadProducts/', {
                'business_id': second.id, 'category_id': self.category.id, 'hashtag_id': hashtag.id,
                'name': 'Coat', 'description': '', 'price': '20',
                'file': SimpleUploadedFile('coat.png', image.getvalue(), content_type='image/png'),
            }, format='multipart')
        self.assertEqual(upload.status_code, 201)
        self.assertEqual(Product.objects.get(name='Coat').business_id, second.id)
        Product.objects.filter(name='Coat').update(pending=False)

        first_products = self.client.get(f'/mobile/products/{self.category.id}/{self.account.id}/?business_id={first.id}')
        second_products = self.client.get(f'/mobile/products/{self.category.id}/{self.account.id}/?business_id={second.id}')
        self.assertEqual([item['name'] for item in first_products.data], ['Dress'])
        self.assertEqual([item['name'] for item in second_products.data], ['Coat'])
        first_profile_products = self.client.get(f'/mobile/getProduct/{self.account.id}/?business_id={first.id}')
        self.assertEqual([item['name'] for item in first_profile_products.data['results']], ['Dress'])
        Product.objects.filter(name='Coat').update(pending=None)
        rejected_products = self.client.get(f'/mobile/getProduct/{self.account.id}/?business_id={second.id}')
        self.assertEqual(rejected_products.data['results'], [])
        self.assertEqual(self.client.post('/mobile/updateBusiness/', {'businessName': 'Wrong'}, format='json').status_code, 400)

        update = self.client.post('/mobile/updateBusiness/', {
            'business_id': second.id, 'businessName': 'Updated', 'businessPhone': '12345',
            'description': '', 'address': 'Address', 'tiktok': '', 'instagram': '',
            'youtube': '', 'website': '', 'lat': '', 'long': '',
        }, format='json')
        self.assertEqual(update.status_code, 200)
        first.refresh_from_db()
        second.refresh_from_db()
        self.assertEqual(first.businessName, 'First')
        self.assertEqual(second.businessName, 'Updated')
        self.assertEqual(self.client.delete(f'/mobile/deleteBusiness/?business_id={first.id}').status_code, 409)
        self.assertEqual(self.client.delete(f'/mobile/deleteBusiness/?business_id={second.id}').status_code, 409)
        self.assertTrue(CategoryUser.objects.filter(id=first.id).exists())


class AppActivityTests(TestCase):
    def setUp(self):
        self.user = User.objects.create_user(username='test-phone', password='test-password')
        self.client = APIClient()
        self.session_id = 'a' * 32

    def test_requires_login(self):
        response = self.client.post('/mobile/activity/', {
            'session_id': self.session_id, 'duration_seconds': 12,
        }, format='json')
        self.assertEqual(response.status_code, 401)

    def test_repeated_duration_is_not_double_counted(self):
        token = RefreshToken.for_user(self.user).access_token
        self.client.credentials(HTTP_AUTHORIZATION=f'Bearer {token}')
        for duration in (10, 30, 20):
            response = self.client.post('/mobile/activity/', {
                'session_id': self.session_id, 'duration_seconds': duration,
            }, format='json')
            self.assertEqual(response.status_code, 200)
            self.assertEqual(response.data['user_id'], self.user.id)
        self.assertEqual(AppSession.objects.count(), 1)
        self.assertEqual(AppSession.objects.get().duration_seconds, 30)

    def test_rejects_invalid_duration(self):
        token = RefreshToken.for_user(self.user).access_token
        self.client.credentials(HTTP_AUTHORIZATION=f'Bearer {token}')
        response = self.client.post('/mobile/activity/', {
            'session_id': self.session_id, 'duration_seconds': -1,
        }, format='json')
        self.assertEqual(response.status_code, 400)
        self.assertEqual(AppSession.objects.count(), 0)


class ProductInteractionTests(TestCase):
    def setUp(self):
        self.user = User.objects.create_user(username='viewer', password='test-password')
        account = Account.objects.create(user=self.user, user_name='Viewer')
        category = CategoryTitle.objects.create(name='Clothing')
        self.product = Product.objects.bulk_create([Product(user=account, category=category, name='Dress', price=10, pending=False)])[0]
        self.client = APIClient()

    def test_requires_login_and_keeps_users_separate(self):
        path = f'/mobile/products/{self.product.id}/interaction/'
        self.assertEqual(self.client.post(path, {'action': 'view'}, format='json').status_code, 401)
        other = User.objects.create_user(username='other', password='test-password')
        self.client.credentials(HTTP_AUTHORIZATION=f'Bearer {RefreshToken.for_user(other).access_token}')
        self.assertEqual(self.client.post(path, {'action': 'view'}, format='json').status_code, 200)
        self.assertFalse(ProductInteraction.objects.filter(user=self.user).exists())

    def test_views_accumulate_and_favorite_is_current_state(self):
        self.client.credentials(HTTP_AUTHORIZATION=f'Bearer {RefreshToken.for_user(self.user).access_token}')
        path = f'/mobile/products/{self.product.id}/interaction/'
        for _ in range(2):
            self.assertEqual(self.client.post(path, {'action': 'view'}, format='json').status_code, 200)
        for favorite in (True, True, False):
            self.assertEqual(self.client.post(path, {'action': 'favorite', 'favorite': favorite}, format='json').status_code, 200)
        interaction = ProductInteraction.objects.get(user=self.user, product=self.product)
        self.assertEqual(interaction.view_count, 2)
        self.assertIsNotNone(interaction.last_viewed_at)
        self.assertFalse(interaction.favorite)
        self.assertIsNone(interaction.favorited_at)

    def test_favorite_list_is_private_and_tracks_current_state(self):
        path = '/mobile/my/favorites/'
        self.assertEqual(self.client.get(path).status_code, 401)
        self.client.credentials(HTTP_AUTHORIZATION=f'Bearer {RefreshToken.for_user(self.user).access_token}')
        self.assertEqual(self.client.get(path).data, [])
        interaction_path = f'/mobile/products/{self.product.id}/interaction/'
        self.client.post(interaction_path, {'action': 'favorite', 'favorite': True}, format='json')
        listed = self.client.get(path)
        self.assertEqual(listed.status_code, 200)
        self.assertEqual([product['id'] for product in listed.data], [self.product.id])
        other = User.objects.create_user(username='other-favorites', password='test-password')
        self.client.credentials(HTTP_AUTHORIZATION=f'Bearer {RefreshToken.for_user(other).access_token}')
        self.assertEqual(self.client.get(path).data, [])


class DiscoveryFeedTests(TestCase):
    def setUp(self):
        user = User.objects.create_user(username='discovery-owner', password='test-password')
        account = Account.objects.create(user=user, user_name='Discovery owner')
        self.selected = CategoryUser.objects.bulk_create([
            CategoryUser(user=account, businessName='Selected', status='active'),
        ])[0]
        other = CategoryUser.objects.bulk_create([
            CategoryUser(user=account, businessName='Other', status='active'),
        ])[0]
        Product.objects.bulk_create(
            [Product(user=account, business=self.selected, name=f'Selected {i}', price=10, pending=False) for i in range(4)]
            + [Product(user=account, business=other, name=f'Other {i}', price=10, pending=False) for i in range(7)]
            + [Product(user=account, business=self.selected, name='Pending', price=10, pending=True)]
        )
        self.client = APIClient()

    def ids(self, page, size=5):
        response = self.client.get('/mobile/getProductsPopular/', {'page': page, 'size': size, 'seed': 123})
        self.assertEqual(response.status_code, 200)
        return [item['id'] for item in response.data['results']]

    def test_random_pages_are_stable_and_do_not_repeat_products(self):
        first = self.ids(1)
        self.assertEqual(first, self.ids(1))
        combined = first + self.ids(2) + self.ids(3)
        self.assertEqual(len(combined), 11)
        self.assertEqual(len(set(combined)), 11)

    def test_only_business_and_boost_modes(self):
        setting = DiscoveryFeedSettings.objects.create(id=1, mode='only', business=self.selected, expires_at=timezone.now() + timedelta(hours=1))
        only_ids = self.ids(1)
        self.assertEqual(set(only_ids), set(Product.objects.filter(business=self.selected, pending=False).values_list('id', flat=True)))
        setting.mode = 'boost'
        setting.save(update_fields=['mode'])
        boosted = self.ids(1) + self.ids(2) + self.ids(3)
        self.assertEqual(len(set(boosted)), 11)
        first_six_owners = Product.objects.filter(id__in=boosted[:6], business=self.selected).count()
        self.assertEqual(first_six_owners, 4)

    def test_expired_selection_falls_back_to_random(self):
        DiscoveryFeedSettings.objects.create(id=1, mode='only', business=self.selected, expires_at=timezone.now() - timedelta(seconds=1))
        self.assertEqual(len(self.ids(1)), 5)
