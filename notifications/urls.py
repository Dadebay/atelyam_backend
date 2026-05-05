from rest_framework import routers
from django.urls import path, include

from notifications.views import deviceid

urlpatterns = [
    path('deviceid/', deviceid, name='deviceid'),

]
