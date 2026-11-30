from django.contrib import admin

from notifications.models import Notification, Devices

# Register your models here.
class DevicesAdmin(admin.ModelAdmin):
    list_display = ('id','account')
    search_fields = ('account__user__username',)
admin.site.register(Notification)
admin.site.register(Devices, DevicesAdmin)
