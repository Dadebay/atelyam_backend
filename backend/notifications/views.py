from django.db import transaction
from django.utils import timezone
from rest_framework import status
from rest_framework.decorators import api_view, permission_classes
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response

from mobile.models import Account
from notifications.models import Devices


def valid_device_id(value):
    return isinstance(value, str) and 20 <= len(value) <= 2048


@api_view(['POST'])
@permission_classes([IsAuthenticated])
def deviceid(request):
    device_id = request.data.get('device_id')
    if not valid_device_id(device_id):
        return Response({'error': 'invalid device_id'}, status=status.HTTP_400_BAD_REQUEST)

    platform = request.data.get('platform', '')
    model = request.data.get('model', '')
    os_version = request.data.get('os_version', '')
    if platform not in ('', 'ios', 'android', 'other') or not isinstance(model, str) or len(model) > 128 or not isinstance(os_version, str) or len(os_version) > 64:
        return Response({'error': 'invalid device info'}, status=status.HTTP_400_BAD_REQUEST)

    account = Account.objects.filter(user=request.user).first()
    if account is None:
        return Response({'error': 'account required'}, status=status.HTTP_400_BAD_REQUEST)

    with transaction.atomic():
        existing = Devices.objects.filter(device=device_id)
        if existing.exists():
            existing.update(account=account, platform=platform, model=model.strip(), os_version=os_version.strip(), last_registered_at=timezone.now())
            return Response({'ok': True})
        Devices.objects.create(device=device_id, account=account, platform=platform, model=model.strip(), os_version=os_version.strip(), last_registered_at=timezone.now())
    return Response({'ok': True}, status=status.HTTP_201_CREATED)


@api_view(['POST'])
@permission_classes([IsAuthenticated])
def remove_deviceid(request):
    device_id = request.data.get('device_id')
    if not valid_device_id(device_id):
        return Response({'error': 'invalid device_id'}, status=status.HTTP_400_BAD_REQUEST)
    Devices.objects.filter(account__user=request.user, device=device_id).delete()
    return Response({'ok': True})
