from django.shortcuts import render
from rest_framework import status
from rest_framework.decorators import api_view, permission_classes
from rest_framework.permissions import IsAuthenticated, AllowAny
from rest_framework.response import Response

from notifications.models import Devices


# Create your views here.
@permission_classes([AllowAny])
@api_view(['POST'])
def deviceid(request):
    data = request.data
    user = None
    # print('wwwwww')
    if request.user.is_authenticated:
        user = request.user.account.id
    device_id = data.get('device_id')
    dd = Devices.objects.filter(device=device_id)
    print(user)
    if dd:
        dd.delete()
        dd = Devices.objects.filter(account_id=user).first()
        if dd:
            dd.device=device_id
            dd.save()
            print('sohr edildi')
        else:
            m = Devices.objects.create(device=device_id, account_id=user)
            print('create edildi')
            return Response(status=status.HTTP_201_CREATED)
        return Response(status=status.HTTP_200_OK)
    else:
        m = Devices.objects.create(device=device_id, account_id=user)
        print('create edildi. 333')
        return Response(status=status.HTTP_201_CREATED)

