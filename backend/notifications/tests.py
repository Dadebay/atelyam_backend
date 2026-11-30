from django.contrib.auth.models import User
from django.test import TestCase
from rest_framework.test import APIClient
from rest_framework_simplejwt.tokens import RefreshToken

from mobile.models import Account
from notifications.models import Devices


class DeviceRemovalTests(TestCase):
    def test_removes_only_signed_in_users_device(self):
        first = User.objects.create_user(username='first', password='password')
        second = User.objects.create_user(username='second', password='password')
        first_account = Account.objects.create(user=first, user_name='First')
        second_account = Account.objects.create(user=second, user_name='Second')
        first_token = 'first-device-token-12345'
        second_token = 'second-device-token-12345'
        Devices.objects.create(account=first_account, device=first_token)
        Devices.objects.create(account=second_account, device=second_token)

        client = APIClient()
        client.credentials(HTTP_AUTHORIZATION=f'Bearer {RefreshToken.for_user(first).access_token}')
        response = client.post('/notifications/deviceid/remove/', {'device_id': second_token}, format='json')
        self.assertEqual(response.status_code, 200)
        self.assertTrue(Devices.objects.filter(device=second_token).exists())

        response = client.post('/notifications/deviceid/remove/', {'device_id': first_token}, format='json')
        self.assertEqual(response.status_code, 200)
        self.assertFalse(Devices.objects.filter(device=first_token).exists())

    def test_registration_links_token_to_authenticated_account(self):
        first = User.objects.create_user(username='first', password='password')
        second = User.objects.create_user(username='second', password='password')
        first_account = Account.objects.create(user=first, user_name='First')
        second_account = Account.objects.create(user=second, user_name='Second')
        token = 'device-token-123456789012345'
        Devices.objects.create(account=first_account, device=token)

        client = APIClient()
        response = client.post('/notifications/deviceid/', {'device_id': token}, format='json')
        self.assertEqual(response.status_code, 401)

        client.credentials(HTTP_AUTHORIZATION=f'Bearer {RefreshToken.for_user(second).access_token}')
        response = client.post('/notifications/deviceid/', {'device_id': token, 'platform': 'android', 'model': 'Pixel 9', 'os_version': '16'}, format='json')
        self.assertEqual(response.status_code, 200)
        self.assertEqual(Devices.objects.get(device=token).account, second_account)
        self.assertEqual(Devices.objects.get(device=token).model, 'Pixel 9')
        self.assertEqual(Devices.objects.get(device=token).platform, 'android')
        self.assertIsNotNone(Devices.objects.get(device=token).last_registered_at)

        response = client.post('/notifications/deviceid/', {'device_id': token}, format='json')
        self.assertEqual(response.status_code, 200)
        self.assertEqual(Devices.objects.filter(device=token).count(), 1)
