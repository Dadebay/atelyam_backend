from django.contrib import admin

from mobile.models import Account, Otps, CategoryTitle, CategoryUser, Product, Banners, Hashtags, AboutUs, Images, \
    LimitOfProducts, Devices, Phones, Uzotps, Razmer, Clients, Values, Expenses


class LimitOfAdmin(admin.ModelAdmin):
    model = LimitOfProducts
    list_display = ('user', 'limit')


class DevicesAdmin(admin.ModelAdmin):
    model = Devices
    list_display = ('device', 'product')


class ProductAdmin(admin.ModelAdmin):
    model = Product
    list_display = ('name', 'category', 'hashtag', 'price', 'user', 'pending')


class CategoryUserAdmin(admin.ModelAdmin):
    model = CategoryUser
    list_display = ('user', 'businessName', 'status')


class OtpsAdmin(admin.ModelAdmin):
    model = Otps
    list_display = ('phone', 'otp', 'validate', 'send')


class UZOtpsAdmin(admin.ModelAdmin):
    model = Uzotps
    list_display = ('phone', 'otp', 'validate', 'send')


class HashtagsAdmin(admin.ModelAdmin):
    model = Hashtags
    list_display = ('name', 'count','place')




    class Meta:
        model = Clients


admin.site.register(Clients)
# admin.site.register(Razmer)
admin.site.register(Values)

# Register your models here.
admin.site.register(Account)
admin.site.register(Otps, OtpsAdmin)
admin.site.register(Uzotps, UZOtpsAdmin)
admin.site.register(CategoryTitle)
admin.site.register(CategoryUser, CategoryUserAdmin)
admin.site.register(Product, ProductAdmin)
admin.site.register(Banners)
admin.site.register(Hashtags, HashtagsAdmin)
admin.site.register(AboutUs)
admin.site.register(Images)
admin.site.register(LimitOfProducts, LimitOfAdmin)
admin.site.register(Devices, DevicesAdmin)
admin.site.register(Phones)
admin.site.register(Expenses)
