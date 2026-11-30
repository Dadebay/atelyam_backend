from rest_framework import routers
from django.urls import path, include

from notifications.views import deviceid, remove_deviceid

urlpatterns = [
    path('deviceid/', deviceid, name='deviceid'),
    path('deviceid/remove/', remove_deviceid, name='remove_deviceid'),

]
