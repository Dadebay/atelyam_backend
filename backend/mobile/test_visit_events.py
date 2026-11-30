from datetime import timedelta
from uuid import uuid4

from django.contrib.auth.models import User
from django.test import TestCase
from django.utils import timezone
from rest_framework.test import APIClient
from mobile.models import Account, CategoryTitle, CategoryUser, Hashtags, Product, VisitEvent


class VisitEventTests(TestCase):
    def setUp(self):
        self.user = User.objects.create_user(username='visit-test')
        account = Account.objects.create(user=self.user, user_name='Viewer')
        self.product = Product.objects.bulk_create([Product(user=account, name='Dress', price=10, pending=False)])[0]
        self.business = CategoryUser.objects.bulk_create([CategoryUser(user=account, businessName='Shop', status='active')])[0]
        self.category = Hashtags.objects.create(name='Dresses')
        self.business_category = CategoryTitle.objects.create(name='Tailors')
        self.client = APIClient()

    def event(self, kind='product', target=None, **overrides):
        return {'event_id': uuid4().hex, 'kind': kind, 'target_id': target or self.product.id,
                'occurred_at': timezone.now().isoformat(), **overrides}

    def post(self, *events):
        return self.client.post('/mobile/visits/', {'events': list(events)}, format='json')

    def test_authentication_and_idempotent_retries_keep_real_repeat_visits(self):
        event = self.event()
        self.assertEqual(self.post(event).status_code, 400)
        self.client.force_authenticate(self.user)
        self.assertEqual(self.post(event).data['accepted'], 1)
        self.assertEqual(self.post(event).data['duplicates'], 1)
        self.assertEqual(self.post(self.event()).data['accepted'], 1)
        self.assertEqual(VisitEvent.objects.count(), 2)
        self.assertEqual(VisitEvent.objects.values('user_id').distinct().count(), 1)
        self.product.refresh_from_db()
        self.assertEqual(self.product.viewcount, 0)  # Legacy counters are not double-counted.

    def test_server_assigns_user_and_supports_all_target_kinds(self):
        self.client.force_authenticate(self.user)
        items = [self.event(kind, entity.id, user_id=999999) for kind, entity in
                 [('product', self.product), ('business', self.business), ('category', self.category), ('business_category', self.business_category)]]
        self.assertEqual(self.post(*items).data['accepted'], 4)
        self.assertEqual(set(VisitEvent.objects.values_list('user_id', flat=True)), {self.user.id})

    def test_guest_retries_login_and_user_spoofing(self):
        visitor = uuid4().hex
        event = self.event(visitor_id=visitor, user_id=self.user.id)
        self.assertEqual(self.post(event).data['accepted'], 1)
        self.assertEqual(self.post(event).data['duplicates'], 1)
        self.assertIsNone(VisitEvent.objects.get().user_id)
        self.client.force_authenticate(self.user)
        self.assertEqual(self.post(event).data['duplicates'], 1)
        self.assertIsNone(VisitEvent.objects.get().user_id)  # A guest visit is not reassigned at login.
        self.assertEqual(self.post(self.event(visitor_id=visitor)).data['accepted'], 1)
        self.assertEqual(VisitEvent.objects.values('visitor_id').distinct().count(), 1)
        self.assertEqual(VisitEvent.objects.filter(user=self.user).count(), 1)

    def test_invalid_batch_is_atomic_and_bounded(self):
        self.client.force_authenticate(self.user)
        for invalid in [self.event(kind='unknown'), self.event(target_id=True), self.event(occurred_at='invalid'), self.event(event_id='bad')]:
            self.assertEqual(self.post(self.event(), invalid).status_code, 400)
        self.assertEqual(self.post(*[self.event() for _ in range(51)]).status_code, 400)
        self.assertFalse(VisitEvent.objects.exists())

    def test_deleted_private_expired_targets_do_not_poison_offline_batch(self):
        self.client.force_authenticate(self.user)
        self.category.show_on_categories = False
        self.category.save()
        response = self.post(self.event(), self.event(target_id=999999), self.event('category', self.category.id),
                             self.event(occurred_at=(timezone.now() - timedelta(days=8)).isoformat()),
                             self.event(occurred_at=(timezone.now() + timedelta(hours=1)).isoformat()))
        self.assertEqual(response.data, {'accepted': 1, 'duplicates': 0, 'ignored': 4})
