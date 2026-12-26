from decimal import Decimal
from platform import processor

from ckeditor.fields import RichTextField
from django.contrib.auth.models import User
from django.db import models
from django.db.models import Q

from django_resized import ResizedImageField

from notifications.notification import send_notification


# Create your models here.


class Account(models.Model):
    user = models.OneToOneField(User, on_delete=models.CASCADE)
    user_name = models.CharField(max_length=255)
    created = models.DateTimeField(auto_now_add=True)
    # Highest total-view milestone the owner was already told about.
    view_milestone = models.PositiveIntegerField(default=0, db_default=0)

    def __str__(self):
        return self.user.username


class AppSession(models.Model):
    user = models.ForeignKey(User, on_delete=models.CASCADE, related_name='app_sessions')
    session_id = models.CharField(max_length=64)
    started_at = models.DateTimeField(auto_now_add=True)
    last_seen_at = models.DateTimeField(auto_now=True)
    duration_seconds = models.PositiveIntegerField(default=0)

    class Meta:
        constraints = [models.UniqueConstraint(fields=['user', 'session_id'], name='mobile_appsession_user_session_key')]
        indexes = [models.Index(fields=['user', '-last_seen_at'], name='appsession_user_seen_idx')]


class ProductInteraction(models.Model):
    user = models.ForeignKey(User, on_delete=models.CASCADE, related_name='product_interactions')
    product = models.ForeignKey('Product', on_delete=models.CASCADE, related_name='user_interactions')
    view_count = models.PositiveIntegerField(default=0)
    last_viewed_at = models.DateTimeField(null=True, blank=True)
    favorite = models.BooleanField(default=False)
    favorited_at = models.DateTimeField(null=True, blank=True)

    class Meta:
        constraints = [models.UniqueConstraint(fields=['user', 'product'], name='mobile_user_product_interaction_key')]
        indexes = [models.Index(fields=['user', '-last_viewed_at'], name='productaction_user_view_idx')]


class VisitEvent(models.Model):
    """New app visits; legacy counters are intentionally kept separate."""
    user = models.ForeignKey(User, on_delete=models.CASCADE, null=True, blank=True)
    visitor_id = models.UUIDField(null=True, blank=True)
    event_id = models.UUIDField()
    kind = models.CharField(max_length=24, choices=[
        ('product', 'Product'), ('business', 'Business'),
        ('category', 'Product category'), ('business_category', 'Business type'),
    ])
    target_id = models.PositiveBigIntegerField()
    occurred_at = models.DateTimeField()
    received_at = models.DateTimeField(auto_now_add=True)

    class Meta:
        constraints = [
            models.UniqueConstraint(fields=['user', 'event_id'], name='mobile_visit_user_event_key'),
            models.UniqueConstraint(fields=['visitor_id', 'event_id'], name='mobile_visit_device_event_key'),
            models.CheckConstraint(condition=Q(user__isnull=False) | Q(visitor_id__isnull=False), name='mobile_visit_identity_required'),
        ]
        indexes = [
            models.Index(fields=['occurred_at', 'kind'], name='mobile_visit_time_kind_idx'),
            models.Index(fields=['kind', 'target_id', 'occurred_at'], name='mobile_visit_target_time_idx'),
        ]


class Otps(models.Model):
    phone = models.CharField(max_length=255)
    validate = models.BooleanField(default=False)
    send = models.BooleanField(default=False)
    created = models.DateTimeField(auto_now_add=True)

    otp = models.CharField(max_length=255)

    def __str__(self):
        return self.phone

    def save(self, *args, **kwargs):
        mod = Otps.objects.filter(phone=self.phone)
        mod.delete()
        super(Otps, self).save(*args, **kwargs)

class Uzotps(models.Model):
    phone = models.CharField(max_length=255)
    validate = models.BooleanField(default=False)
    send = models.BooleanField(default=False)
    created = models.DateTimeField(auto_now_add=True)

    otp = models.CharField(max_length=255)

    def __str__(self):
        return self.phone

    def save(self, *args, **kwargs):
        mod = Uzotps.objects.filter(phone=self.phone)
        mod.delete()
        super(Uzotps, self).save(*args, **kwargs)


class CategoryTitle(models.Model):
    name = models.CharField(max_length=255)
    name_en = models.CharField(max_length=255,blank=True, null=True)
    name_ru = models.CharField(max_length=255,blank=True, null=True)
    name_ch = models.CharField(max_length=255,blank=True, null=True)
    name_uz = models.CharField(max_length=255,blank=True, null=True)
    name_tr = models.CharField(max_length=255,blank=True, null=True)

    place = models.IntegerField(default=0)
    show_on_home = models.BooleanField(default=True)
    img = ResizedImageField(force_format="WEBP", quality=75, upload_to='category/', blank=True, null=True)
    created = models.DateTimeField(auto_now_add=True)

    def __str__(self):
        return self.name


class Hashtags(models.Model):
    name = models.CharField(max_length=255)
    name_en = models.CharField(max_length=255, blank=True, null=True)
    name_ru = models.CharField(max_length=255, blank=True, null=True)
    name_ch = models.CharField(max_length=255, blank=True, null=True)
    name_uz = models.CharField(max_length=255, blank=True, null=True)
    name_tr = models.CharField(max_length=255, blank=True, null=True)
    place= models.IntegerField(default=0)
    show_on_categories = models.BooleanField(default=True)

    count = models.IntegerField(default=0)
    logo = ResizedImageField(force_format="WEBP", quality=75, upload_to='hashtag_logo/', blank=True, null=True)

    def __str__(self):
        return self.name


class CategoryUser(models.Model):
    user = models.ForeignKey(Account, on_delete=models.CASCADE)
    businessName = models.CharField(max_length=255, null=True)
    businessPhone = models.CharField(max_length=255, null=True)
    back_photo = ResizedImageField(force_format="WEBP", quality=75, upload_to='back_photos/', blank=True, null=True)
    description = models.TextField(blank=True)
    address = models.CharField(max_length=255, blank=True, null=True)
    tiktok = models.CharField(max_length=255, blank=True, null=True)
    instagram = models.CharField(max_length=255, blank=True, null=True)
    youtube = models.CharField(max_length=255, blank=True, null=True)
    website = models.CharField(max_length=255, blank=True, null=True)
    created = models.DateTimeField(auto_now_add=True)
    popular = models.BooleanField(default=False)
    featured_place = models.PositiveIntegerField(default=0)
    st = (("active", "Active"), ("inactive", "Inactive"), ("pending", "Pending"))
    status = models.CharField(max_length=26, choices=st, default="pending")
    lat=models.CharField(max_length=255, blank=True, null=True)
    long=models.CharField(max_length=255, blank=True, null=True)

    def __str__(self):
        return self.user.user_name

    def getCat(self, cat_id):
        m = Product.objects.filter(category_id=cat_id).first()
        return
    def save(self, *args, **kwargs):
        if self.status== "active":
            try:
                from notifications.models import Notification

                Notification.objects.create(
                    title="Gutlaýarys !",
                    body="Biznes hasabyňyz tassyklanyp, ulanmaga taýyn edildi. Hasabyňyza girip, haryt goşup başlap bilersiňiz.")
            except Exception as e:
                print(e)
        super(CategoryUser,self).save(*args, **kwargs)


class DiscoveryFeedSettings(models.Model):
    mode = models.CharField(max_length=16, choices=(('random', 'Random'), ('only', 'Only business'), ('boost', 'Boost business')), default='random')
    business = models.ForeignKey(CategoryUser, on_delete=models.SET_NULL, null=True, blank=True)
    expires_at = models.DateTimeField(null=True, blank=True)

    def __str__(self):
        return self.mode

class Clients(models.Model):
    categoryuser = models.ForeignKey(CategoryUser, on_delete=models.CASCADE)
    name = models.CharField(max_length=255)
    phone = models.CharField(max_length=255,blank=True, null=True)
    outstanding=models.DecimalField(decimal_places=2, max_digits=10,blank=True, null=True)
    totalspend=models.DecimalField(decimal_places=2, max_digits=10,blank=True, null=True)
    ordercount=models.IntegerField(default=0)
    created = models.DateTimeField(auto_now_add=True)



    def save(self, *args, **kwargs):
        # Check if this is a brand new client being created
        is_new_client = self.pk is None

        # Save the client FIRST so it gets an ID in the database
        super(Clients, self).save(*args, **kwargs)

        # If it's a new client, automatically create the Razmer objects
        if is_new_client:
            mod=Values.objects.all()
            for i in mod:
                Razmer.objects.create(clients=self,name=i.name)


            # Create as many default sizes as you want here

    def __str__(self):
        return self.name

class Orders(models.Model):
    client = models.ForeignKey(Clients, on_delete=models.CASCADE)
    created = models.DateTimeField(auto_now_add=True)
    price = models.DecimalField(decimal_places=2, max_digits=10,blank=True, null=True)
    due=models.DecimalField(decimal_places=2, max_digits=10,blank=True, null=True)
    order_name=models.CharField(max_length=255,blank=True, null=True)
    status=models.CharField(max_length=26)
    image = models.ImageField(upload_to='order_images/', blank=True, null=True)

    def save(self, *args, **kwargs):
        if self.pk:
            # --- EDITING AN EXISTING ORDER ---
            # Fetch the version of the order currently in the database
            old_order = Orders.objects.get(pk=self.pk)
            client = self.client

            # Calculate the differences (New Value - Old Value)
            # If the value is None, treat it as 0
            price_diff = (self.price or 0) - (old_order.price or 0)
            due_diff = (self.due or 0) - (old_order.due or 0)

            # Apply the differences to the client
            client.totalspend = (client.totalspend or 0) + Decimal(price_diff)
            client.outstanding = (client.outstanding or 0) + Decimal(due_diff)
            client.save()

        else:
            # --- CREATING A NEW ORDER ---
            client = self.client

            # 1. Update order count
            client.ordercount += 1

            # 2. Add full price and due amount
            client.totalspend = (client.totalspend or 0) + (self.price or 0)
            client.outstanding = (client.outstanding or 0) + (self.due or 0)

            client.save()

        # Finally, save the actual Order instance
        super(Orders, self).save(*args, **kwargs)

    def delete(self, *args, **kwargs):
        client = self.client

        # 1. Decrease order count (Ensuring it doesn't drop below 0)
        if client.ordercount and client.ordercount > 0:
            client.ordercount -= 1
        else:
            client.ordercount = 0

        # 2. Subtract price and due
        client.totalspend = max((client.totalspend or 0) - (self.price or 0), 0)
        client.outstanding = max((client.outstanding or 0) - (self.due or 0), 0)

        client.save()
        super(Orders, self).delete(*args, **kwargs)

class Razmer(models.Model):
    clients = models.ForeignKey(Clients, on_delete=models.CASCADE)
    name = models.CharField(max_length=255,blank=True, null=True)
    name_en = models.CharField(max_length=255, blank=True, null=True)
    name_ru = models.CharField(max_length=255, blank=True, null=True)
    name_ch = models.CharField(max_length=255, blank=True, null=True)
    name_uz = models.CharField(max_length=255, blank=True, null=True)
    name_tr = models.CharField(max_length=255, blank=True, null=True)
    value=models.CharField(max_length=255,blank=True, null=True)
    def __str__(self):
        return self.name

class Values(models.Model):
    name = models.CharField(max_length=255,blank=True, null=True)
    name_en = models.CharField(max_length=255, blank=True, null=True)
    name_ru = models.CharField(max_length=255, blank=True, null=True)
    name_ch = models.CharField(max_length=255, blank=True, null=True)
    name_uz = models.CharField(max_length=255, blank=True, null=True)
    name_tr = models.CharField(max_length=255, blank=True, null=True)

    def save(self, *args, **kwargs):
        is_new_client = self.pk is None
        super(Values, self).save(*args, **kwargs)
        if is_new_client:
            mod=Clients.objects.all()
            for i in mod:
                Razmer.objects.create(clients_id=i.id,name=self.name,
                                      name_en=self.name_en,name_ru=self.name_ru,
                                      name_ch=self.name_ch,name_uz=self.name_uz,name_tr=self.name_tr,)

    def __str__(self):
        return self.name


class Product(models.Model):
    user = models.ForeignKey(Account, on_delete=models.CASCADE)
    business = models.ForeignKey(CategoryUser, on_delete=models.PROTECT, null=True, blank=True, related_name='products')
    category = models.ForeignKey(CategoryTitle, on_delete=models.SET_NULL, null=True, blank=True)
    hashtag = models.ForeignKey(Hashtags, on_delete=models.CASCADE, null=True, blank=True)
    name = models.CharField(max_length=255)
    description = models.TextField(blank=True)
    description_en = models.CharField(max_length=255, blank=True, null=True)
    description_ru = models.CharField(max_length=255, blank=True, null=True)
    description_ch = models.CharField(max_length=255, blank=True, null=True)
    description_uz = models.CharField(max_length=255, blank=True, null=True)
    description_tr = models.CharField(max_length=255, blank=True, null=True)
    price = models.DecimalField(max_digits=10, decimal_places=2)
    price_ch = models.DecimalField(max_digits=10, decimal_places=2,blank=True, null=True)
    price_uz = models.DecimalField(max_digits=10, decimal_places=2,blank=True, null=True)
    price_tr = models.DecimalField(max_digits=10, decimal_places=2,blank=True, null=True)
    price_ru = models.DecimalField(max_digits=10, decimal_places=2,blank=True, null=True)
    price_en = models.DecimalField(max_digits=10, decimal_places=2,blank=True, null=True)
    img = ResizedImageField(force_format="WEBP", quality=75, upload_to='products/', blank=True, null=True)
    created = models.DateTimeField(auto_now_add=True)
    viewcount = models.IntegerField(default=0)
    # True: awaiting review; False: approved; None: rejected without deleting the record.
    pending = models.BooleanField(default=True, null=True)

    def __str__(self):
        return self.name

    def delete(self, using=None, keep_parents=False):
        has = Hashtags.objects.filter(id=self.hashtag_id).first()
        if has:
            if int(has.count)-1>0:
                has.count = has.count - 1
                has.save()
        super(Product, self).delete(using, keep_parents)

    def save(self, *args, **kwargs):
        k = Hashtags.objects.filter(id=self.hashtag_id).first()
        pro = Product.objects.filter(hashtag_id=self.hashtag_id).count()

        if k:
            # t = k.count
            k.count = pro
            k.save()
        if self.pk:
            pass
        else:
            from notifications.models import Devices

            devices=Devices.objects.filter(account__user__username__in=['62990344', '979758855'])
            tok=devices.values_list('device',flat=True)
            reg_id=list(tok)
            send_notification(registration_ids=reg_id, title='New product added now!', body=f'Owner is { self.user.user_name}')



        super(Product, self).save(*args, **kwargs)


class ProductImport(models.Model):
    """Provenance and deduplication for locally curated merchant products."""
    product = models.OneToOneField(Product, on_delete=models.CASCADE, related_name='import_source')
    source_url = models.URLField(max_length=500, unique=True)
    image_sha256 = models.CharField(max_length=64, unique=True)
    week_start = models.DateField(db_index=True)
    observed_at = models.DateField()
    price_known = models.BooleanField(default=True)
    created = models.DateTimeField(auto_now_add=True)


class Banners(models.Model):
    img = ResizedImageField(force_format="WEBP", quality=75, upload_to='benners/', blank=True, null=True)
    description = models.TextField(blank=True)
    place = models.IntegerField(default=0)
    show_on_home = models.BooleanField(default=True)
    target_product = models.ForeignKey(Product, on_delete=models.SET_NULL, null=True, blank=True, related_name='home_banners')
    target_business = models.ForeignKey(CategoryUser, on_delete=models.SET_NULL, null=True, blank=True, related_name='home_banners')

    class Meta:
        constraints = [models.CheckConstraint(condition=models.Q(target_product__isnull=True) | models.Q(target_business__isnull=True), name='banner_single_target')]


class AboutUs(models.Model):
    description = RichTextField(blank=True, null=True)


class Images(models.Model):
    product = models.ForeignKey(Product, on_delete=models.CASCADE)
    img1 = ResizedImageField(force_format="WEBP", quality=75, upload_to='productImage/', blank=True, null=True)
    img2 = ResizedImageField(force_format="WEBP", quality=75, upload_to='productImage/', blank=True, null=True)
    img3 = ResizedImageField(force_format="WEBP", quality=75, upload_to='productImage/', blank=True, null=True)
    img4 = ResizedImageField(force_format="WEBP", quality=75, upload_to='productImage/', blank=True, null=True)

    def __str__(self):
        return self.product.name


class LimitOfProducts(models.Model):
    user = models.ForeignKey(User, on_delete=models.CASCADE)
    limit = models.IntegerField(default=0)

    def __str__(self):
        return self.user.username


class Devices(models.Model):
    device = models.CharField(max_length=255)
    product = models.ForeignKey(Product, on_delete=models.CASCADE)

    def __str__(self):
        return self.product.name


class Phones(models.Model):
    number = models.CharField(max_length=255)

    def __str__(self):
        return self.number


class Expenses(models.Model):
    categoryuser = models.ForeignKey(CategoryUser, on_delete=models.CASCADE)
    title = models.CharField(max_length=255)  # e.g., "Blue fabric - Amina's dress"
    category = models.CharField(max_length=255)  # e.g., "Fabric & Materials", "Rent"
    amount = models.DecimalField(max_digits=10, decimal_places=2)  # e.g., 25.00
    date = models.DateField(auto_now_add=True)  # Or DateTimeField

    def __str__(self):
        return f"{self.title} - {self.amount}"
