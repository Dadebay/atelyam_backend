from unittest.mock import patch

from django.contrib.auth.models import User
from django.test import TestCase

from mobile.models import Account, Product
from notifications.models import Devices


class InlineThread:
    def __init__(self, target, args, daemon):
        self.run = lambda: target(*args)

    def start(self):
        self.run()


@patch('mobile.view_milestones.Thread', InlineThread)
@patch('mobile.view_milestones.send_notification')
class ViewMilestoneTests(TestCase):
    def setUp(self):
        self.account = Account.objects.create(user=User.objects.create_user(username='owner'), user_name='Owner')
        other = Account.objects.create(user=User.objects.create_user(username='other'), user_name='Other')
        Devices.objects.create(device='owner-token', account=self.account)
        Devices.objects.create(device='other-token', account=other)
        self.first, self.second = Product.objects.bulk_create([
            Product(user=self.account, name='A', price=1, pending=False, viewcount=600),
            Product(user=self.account, name='B', price=1, pending=False, viewcount=398),
        ])

    def view(self, device):
        self.assertEqual(self.client.get(f'/mobile/product/{self.first.pk}/', {'device': device}).status_code, 200)

    def test_owner_is_told_once_when_total_reaches_each_milestone(self, send):
        self.view('a')
        send.assert_not_called()
        self.view('b')
        self.view('b')
        self.view('c')
        send.assert_called_once()
        self.assertEqual(send.call_args.kwargs['registration_ids'], ['owner-token'])
        self.assertIn('1 000', send.call_args.kwargs['title'])

        Product.objects.filter(pk=self.second.pk).update(viewcount=4398)
        self.view('d')
        self.assertEqual(send.call_count, 2)
        self.assertIn('5 000', send.call_args.kwargs['title'])

    def test_push_failure_does_not_break_the_product_page(self, send):
        send.side_effect = RuntimeError('FCM down')
        self.view('a')
        with self.assertLogs('mobile.view_milestones', level='ERROR'):
            self.view('b')

    def test_dropping_below_and_passing_again_stays_silent(self, send):
        self.view('a')
        self.view('b')
        Product.objects.filter(pk=self.second.pk).update(viewcount=397)
        self.view('c')
        self.view('d')
        send.assert_called_once()
