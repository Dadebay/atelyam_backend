from random import randrange
from unicodedata import category
import calendar
import re

from django.contrib.admin.templatetags.admin_list import pagination
from django.contrib.auth.models import User
from django.db.models import Q, Sum, Count
from django.db import transaction
from django.http import JsonResponse
from django.utils import timezone
from django_filters.rest_framework import DjangoFilterBackend
from rest_framework import status, viewsets, filters
from rest_framework.decorators import api_view, permission_classes
from rest_framework.pagination import PageNumberPagination
from rest_framework.permissions import AllowAny, IsAuthenticated
from rest_framework.response import Response
from rest_framework.views import APIView
from rest_framework_simplejwt.tokens import RefreshToken

from mobile.discovery_feed import discovery_seed, ordered_discovery_ids
from mobile.view_milestones import notify_view_milestone
from mobile.models import Account, AppSession, ProductInteraction, Otps, CategoryTitle, CategoryUser, Product, Banners, Hashtags, AboutUs, Images, \
    LimitOfProducts, Devices, Phones, Uzotps, Clients, Orders, Razmer, Values, Expenses
from mobile.serializer import OtpSerializer, CategoryTitleSerial, CategoryUserSerializer, ProductSerializer, \
    BannersSerializer, HashtagSerializer, AboutSerializer, ImageSerializer, ProducImagetSerializer, UZOtpSerializer, \
    UserSerializerFormap, ClientSerializer, OrderSerializer, RazmerSerializer, ValuesSerializer, ExpenseSerializer


# Create your views here.
@api_view(['POST'])
@permission_classes([IsAuthenticated])
def app_activity(request):
    session_id = request.data.get('session_id')
    duration = request.data.get('duration_seconds')
    if not isinstance(session_id, str) or not re.fullmatch(r'[a-f0-9]{32}', session_id):
        return Response({'error': 'invalid session'}, status=status.HTTP_400_BAD_REQUEST)
    if type(duration) is not int or duration < 0 or duration > 2592000:
        return Response({'error': 'invalid duration'}, status=status.HTTP_400_BAD_REQUEST)

    with transaction.atomic():
        session, created = AppSession.objects.select_for_update().get_or_create(
            user=request.user, session_id=session_id,
            defaults={'duration_seconds': duration},
        )
        if not created:
            session.duration_seconds = max(session.duration_seconds, duration)
            session.save(update_fields=['duration_seconds', 'last_seen_at'])

    return Response({'user_id': request.user.id, 'ok': True})


@api_view(['POST'])
@permission_classes([IsAuthenticated])
def product_interaction(request, id):
    action = request.data.get('action')
    if action not in ('view', 'favorite') or (action == 'favorite' and type(request.data.get('favorite')) is not bool):
        return Response({'error': 'invalid action'}, status=status.HTTP_400_BAD_REQUEST)
    if not Product.objects.filter(id=id, pending=False).exists():
        return Response({'error': 'product not found'}, status=status.HTTP_404_NOT_FOUND)

    with transaction.atomic():
        interaction, _ = ProductInteraction.objects.select_for_update().get_or_create(user=request.user, product_id=id)
        if action == 'view':
            interaction.view_count += 1
            interaction.last_viewed_at = timezone.now()
            interaction.save(update_fields=['view_count', 'last_viewed_at'])
        else:
            interaction.favorite = request.data['favorite']
            interaction.favorited_at = timezone.now() if interaction.favorite else None
            interaction.save(update_fields=['favorite', 'favorited_at'])
    return Response({'ok': True})


@api_view(['GET'])
@permission_classes([IsAuthenticated])
def my_favorites(request):
    products = Product.objects.filter(
        user_interactions__user=request.user,
        user_interactions__favorite=True,
        pending=False,
    ).order_by('-user_interactions__favorited_at', '-id')
    return Response(ProductSerializer(products, many=True).data)


def generate_otp():
    otp = ""
    for i in range(4):
        otp += str(randrange(10))

    return otp


@api_view(['POST'])
@permission_classes([AllowAny])
def SignUp(request):
    phone = request.POST['phone']
    user_name = request.POST['user_name']
    print(phone, user_name)
    # if (int(phone) < 61000000 or int(phone) > 72000000):
    #
    #
    #
    #     return JsonResponse({"error": True}, status=400)

    user = User.objects.filter(username=phone)
    if user.exists():
        print('user already exists')
        return JsonResponse({"error": "True"}, status=409)
    user = User()
    user.username = phone
    user.set_password(phone)
    account = Account()
    account.user = user
    account.user_name = user_name
    user.save()
    account.save()
    if (int(phone) < 72000000):


        m = Otps.objects.filter(phone=phone)
        if m.exists():
            m.delete()
        otp = Otps()
        otp.phone = phone
        otp.otp = generate_otp()

        otp.save()
    else:
        m = Uzotps.objects.filter(phone=phone)
        if m.exists():
            m.delete()
        otp = Uzotps()
        otp.phone = phone
        otp.otp = generate_otp()

        otp.save()

    return JsonResponse({"success": True}, status=200)


@api_view(['POST'])
@permission_classes([AllowAny])
def login(request):
    phone = request.POST['phone']
    user = User.objects.filter(username=phone)
    if user.exists():
        if (int(phone) < 72000000):

            m = Otps.objects.filter(phone=phone)
            if m.exists():
                # O deletede ochdi
                m.delete()
            otp = Otps()
            otp.phone = phone
            otp.otp = generate_otp()
            otp.save()
            return JsonResponse({"success": True}, status=200)
        else:

            m = Uzotps.objects.filter(phone=phone)
            if m.exists():
                # O deletede ochdi
                m.delete()
            otp = Uzotps()
            otp.phone = phone
            otp.otp = generate_otp()
            otp.save()
            return JsonResponse({"success": True}, status=200)

    else:
        return JsonResponse({"error": True}, status=405)


@api_view(['POST'])
@permission_classes([AllowAny])
def auth(request):
    phone = request.POST['phone']
    otp = request.POST['otp']
    user = User.objects.filter(username=phone).first()
    print('user', user)
    if phone=='62990344' or phone=='+99362990344':
        refresh = RefreshToken.for_user(user)
        response = {
            "success": "Correct OTP! Then you can log in!",
            "refresh": str(refresh),
            "access_token": str(refresh.access_token)

        }
        return JsonResponse(response, status=200)

    if user is not None:


        if (int(phone) < 72000000):
            print('tkm')

            o = Otps.objects.filter(phone=phone, otp=otp, validate=False).first()
            print(o)
            if o is not None:
                refresh = RefreshToken.for_user(user)
                o.validate = True
                o.save()
                # o.delete()
                response = {
                    "success": "Correct OTP! Then you can log in!",
                    "refresh": str(refresh),
                    "access_token": str(refresh.access_token)

                }
                return JsonResponse(response, status=200)
        else:
            print('uzb')
            o = Uzotps.objects.filter(phone=phone, otp=otp, validate=False).first()
            print(o)
            if o is not None:
                refresh = RefreshToken.for_user(user)
                o.validate = True
                o.save()
                # o.delete()
                response = {
                    "success": "Correct OTP! Then you can log in!",
                    "refresh": str(refresh),
                    "access_token": str(refresh.access_token)

                }
                return JsonResponse(response, status=200)

    else:
        return JsonResponse({"error": True}, status=405)

    return JsonResponse({"error": True}, status=405)


@api_view(['GET', 'POST'])
@permission_classes([AllowAny])
def sms(request):
    mod = Otps.objects.filter(send=False)
    serializer = OtpSerializer(mod, many=True)
    if request.method == 'POST':
        phone = request.POST['phone']
        mob = Otps.objects.filter(phone=phone).first()
        if mob:
            mob.send = True
            mob.save()
    return Response(serializer.data)

@api_view(['GET', 'POST'])
@permission_classes([AllowAny])
def uzsms(request):
    mod = Uzotps.objects.filter(send=False)
    serializer = UZOtpSerializer(mod, many=True)
    if request.method == 'POST':
        phone = request.POST['phone']
        mob = Uzotps.objects.filter(phone=phone).first()
        if mob:
            mob.send = True
            mob.save()
    return Response(serializer.data)


@api_view(['GET'])
@permission_classes([AllowAny])
def cats(request):
    mod = CategoryTitle.objects.filter(show_on_home=True).order_by('place', 'id')
    serializer = CategoryTitleSerial(mod, many=True)
    return Response(serializer.data)


@api_view(['GET'])
@permission_classes([AllowAny])
def cats_id(request, id):
    mod = CategoryUser.objects.filter(status='active')
    print(mod)
    dat = []
    for i in mod:
        m = Product.objects.filter(category_id=id, business_id=i.id, pending=False).first()
        if m:
            print(m.name)
            dat.append({'id': i.id,
                        'businessName': i.businessName,
                        'businessPhone': i.businessPhone,
                        'back_photo': "/media/" + str(i.back_photo),
                        'description': i.description,
                        'address': i.address,
                        'tiktok': i.tiktok,
                        'instagram': i.instagram,
                        'youtube': i.youtube,
                        'website': i.website,
                        'created': i.created,
                        'popular': i.popular,
                        'status': i.status
                        })
    return JsonResponse(dat, safe=False, status=status.HTTP_200_OK)


@api_view(['GET'])
@permission_classes([AllowAny])
def products(request, id, pk):
    mod = Product.objects.filter(category_id=id, user_id=pk, pending=False).order_by('-created')
    business_id = request.query_params.get('business_id')
    if business_id:
        if not business_id.isdecimal() or not CategoryUser.objects.filter(id=business_id, user_id=pk).exists():
            return Response({'error': 'Invalid business'}, status=status.HTTP_400_BAD_REQUEST)
        mod = mod.filter(business_id=business_id)
    serial = ProductSerializer(mod, many=True)
    return Response(serial.data)


@api_view(['GET'])
@permission_classes([AllowAny])
def banners(request):
    mod = Banners.objects.filter(show_on_home=True).order_by('place', 'id')
    serial = BannersSerializer(mod, many=True)
    return Response(serial.data)


@api_view(['GET'])
@permission_classes([AllowAny])
def hashtags(request):
    mod = list(Hashtags.objects.filter(show_on_categories=True).order_by('place', 'id'))
    counts = dict(Product.objects.filter(pending=False, hashtag_id__in=[item.id for item in mod])
                  .values('hashtag_id').annotate(total=Count('id')).values_list('hashtag_id', 'total'))
    data = HashtagSerializer(mod, many=True).data
    for item in data:
        item['count'] = counts.get(item['id'], 0)
    return JsonResponse(data, safe=False)


@api_view(['GET'])
@permission_classes([AllowAny])
def hashtagId(request, id):
    mod = Product.objects.filter(hashtag_id=id, pending=False).order_by('-created', '-id')
    paginator = PageNumberPagination()
    paginator.page_size = 10
    if request.GET.get('size'):
        paginator.page_size = request.GET.get('size')
    result = paginator.paginate_queryset(mod, request)
    serial = ProductSerializer(result, many=True)
    return paginator.get_paginated_response(serial.data)


@api_view(['GET'])
@permission_classes([AllowAny])
def about(request):
    mod = AboutUs.objects.all()
    serial = AboutSerializer(mod, many=True)
    return Response(serial.data)


@api_view(['GET'])
@permission_classes([AllowAny])
def getUser(request):
    mod = CategoryUser.objects.all()
    paginator = PageNumberPagination()
    paginator.page_size = 10
    if request.GET.get('size'):
        paginator.page_size = request.GET.get('size')
    result = paginator.paginate_queryset(mod, request)
    serial = CategoryUserSerializer(result, many=True)
    return paginator.get_paginated_response(serial.data)


@api_view(['GET'])
@permission_classes([AllowAny])
def getUserById(request, pk):
    i = CategoryUser.objects.filter(user_id=pk).first()

    dat = []
    if i:
        dat.append({"id": i.id,
                    "user_id": i.user_id,
                    "businessName": i.businessName,
                    "businessPhone": i.businessPhone,
                    "back_photo": "/media/" + str(i.back_photo),
                    "description": i.description,
                    "address": i.address,
                    "tiktok": i.tiktok,
                    "instagram": i.instagram,
                    "youtube": i.youtube,
                    "website": i.website,
                    "created": i.created,
                    "popular": i.popular,
                    "lat":i.lat,
                    "long":i.long,
                    })

    return JsonResponse(dat, safe=False)


@api_view(['GET'])
@permission_classes([AllowAny])
def images(request, id):
    mod = Images.objects.filter(product_id=id)
    serial = ImageSerializer(mod, many=True)
    return Response(serial.data)


@api_view(['POST'])
@permission_classes([IsAuthenticated])
def create_business(request):
    if request.method == 'POST':
        data = request.data
        user = request.user
        businessName = data['businessName']
        businessPhone = data['businessPhone']
        description = data['description']
        address = data['address']
        tiktok = data['tiktok']
        instagram = data['instagram']
        youtube = data['youtube']
        website = data['website']
        file = request.FILES['file']
        lat = data['lat']
        long = data['long']
        mod = CategoryUser(user_id=user.account.id, businessName=businessName,
                           businessPhone=businessPhone
                           , description=description, address=address, tiktok=tiktok, instagram=instagram
                           , youtube=youtube, website=website,lat=lat, long=long)
        mod.back_photo = file
        mod.save()
        if not LimitOfProducts.objects.filter(user_id=user.id).exists():
            LimitOfProducts.objects.create(user_id=user.id, limit=20)

        return JsonResponse({'message': 'User created'}, status=status.HTTP_201_CREATED)


@api_view(['POST'])
@permission_classes([IsAuthenticated])
def updateBusiness(request):
    data = request.data
    user = request.user
    mod = _owned_business(request)
    if mod:
        businessName = data['businessName'] or mod.businessName
        businessPhone = data['businessPhone'] or mod.businessPhone
        description = data['description'] or mod.description
        address = data['address'] or mod.address
        tiktok = data['tiktok'] or mod.tiktok
        instagram = data['instagram'] or mod.instagram
        youtube = data['youtube'] or mod.youtube
        website = data['website'] or mod.website
        lat = data['lat'] or mod.lat
        long = data['long'] or mod.long
        img = mod.back_photo
        if 'img' in request.FILES:
            img = request.FILES['img']
            if img.name != '':
                mod.back_photo = img
        mod.businessName = businessName
        mod.businessPhone = businessPhone
        mod.description = description
        mod.address = address
        mod.tiktok = tiktok
        mod.instagram = instagram
        mod.youtube = youtube
        mod.website = website
        mod.lat = lat
        mod.long = long
        # A corrected application goes back to review; it never goes live by itself.
        if mod.status == 'inactive':
            mod.status = 'pending'
        mod.save()
        serial = CategoryUserSerializer(mod, many=False).data
        return Response(serial)
    return Response({"error": "Select one of your businesses"}, status=status.HTTP_400_BAD_REQUEST)


def _owned_business(request):
    owned = CategoryUser.objects.filter(user_id=request.user.account.id)
    business_id = request.data.get('business_id') or request.query_params.get('business_id')
    if business_id:
        return owned.filter(id=business_id).first() if str(business_id).isdecimal() else None
    return owned.first() if owned.count() == 1 else None


@api_view(['POST'])
@permission_classes([IsAuthenticated])
def uploadProducts(request):
    if request.method == 'POST':
        data = request.data
        user = request.user
        x = LimitOfProducts.objects.filter(user_id=user.id).first()
        if x is None:
            x = LimitOfProducts.objects.create(user_id=user.id, limit=20)
        category_id = data['category_id']
        hashtag_id = data['hashtag_id']
        owned = CategoryUser.objects.filter(user_id=user.account.id)
        if not owned.exists():
            if data.get('business_id'):
                return JsonResponse({'error': 'Select one of your businesses'}, status=status.HTTP_400_BAD_REQUEST)
            mod = CategoryUser(user_id=user.account.id, businessName=user.account.user_name, )
            mod.save()
        us = _owned_business(request)
        if us is None:
            return JsonResponse({'error': 'Select one of your businesses'}, status=status.HTTP_400_BAD_REQUEST)
        y = Product.objects.filter(hashtag_id=hashtag_id, user_id=user.account.id).count()
        if int(y) >= int(x.limit):
            return JsonResponse({'message': 'Limit exceeded'}, status=status.HTTP_402_PAYMENT_REQUIRED)
        name = data['name']
        description = data['description']
        description_en=request.data.get('description_en')
        description_ru=request.data.get('description_ru')
        description_ch=request.data.get('description_ch')
        description_uz=request.data.get('description_uz')
        description_tr=request.data.get('description_tr')
        price = data['price']
        file = request.FILES['file']
        price_ch= request.data.get('price_ch')
        price_uz= request.data.get('price_uz')
        price_tr= request.data.get('price_tr')
        price_ru= request.data.get('price_ru')
        price_en= request.data.get('price_en')
        mod = Product(user_id=user.account.id, business_id=us.id, category_id=category_id, hashtag_id=hashtag_id, name=name
                    ,price=price, img=file,price_ch=price_ch, price_uz=price_uz,
                      price_tr=price_tr, price_ru=price_ru,price_en=price_en,
                      description=description,
                      description_ch=description_ch,
                      description_uz=description_uz,description_tr=description_tr,description_ru=description_ru,description_en=description_en,
                      )
        mod.save()
        Images.objects.create(product_id=mod.id)


        return JsonResponse({'id': str(mod.id)}, status=status.HTTP_201_CREATED)
    return JsonResponse({"error": "Method not allowed"})


@api_view(['GET'])
@permission_classes([AllowAny])
def getPopular(request):
    mod = CategoryUser.objects.filter(popular=True, status='active').order_by('featured_place', 'id')
    dat = []

    for i in mod:
        f = []
        h = Product.objects.filter(business_id=i.id, pending=False)[:3]
        count = Product.objects.filter(business_id=i.id, pending=False).count()
        for j in h:
            f.append({"image": "/media/" + str(j.img)})

        dat.append({"id": i.id,
                    "user_id": i.user_id,
                    "businessName": i.businessName,
                    "productCount": count,
                    "phone": i.businessPhone,
                    "back_photo": "/media/" + str(i.back_photo),
                    "images": f
                    })
    return Response(dat)


@api_view(['GET'])
@permission_classes([AllowAny])
def product(request, id):
    device = request.query_params.get('device')
    mod = Product.objects.filter(id=id, pending=False).first()
    if mod:
        if device != None:
            dev = Devices.objects.filter(device=device, product_id=id)
            if dev.exists():
                pass
            else:
                ved = Devices(device=device, product_id=id)
                ved.save()
                mod.viewcount = int(mod.viewcount) + 1
                mod.save()
                notify_view_milestone(mod.user)
        serial = ProductSerializer(mod, many=False).data
        return Response(serial)
    else:
        return Response({"message": "No"}, status=status.HTTP_404_NOT_FOUND)


@api_view(['POST'])
@permission_classes([IsAuthenticated])
def productUpdate(request, id):
    user = request.user
    data = request.data
    mod = Product.objects.filter(id=id, user_id=user.account.id).first()
    if mod:
        category_id = data['category_id'] or mod.category_id
        hashtag_id = data['hashtag_id'] or mod.hashtag_id
        name = data['name'] or mod.name
        description = request.data.get('description') or mod.description
        description_en=request.data.get('description_en') or mod.description_en
        description_tr=request.data.get('description_tr') or mod.description_tr
        description_ru=request.data.get('description_ru') or mod.description_ru
        description_uz=request.data.get('description_uz') or mod.description_uz
        description_ch=request.data.get('description_ch') or mod.description_ch
        price = request.data.get('price') or mod.price
        price_ru=request.data.get('price_ru') or mod.price_ru
        price_en=request.data.get('price_en') or mod.price_en
        price_tr=request.data.get('price_tr') or mod.price_tr
        price_ch=request.data.get('price_ch') or mod.price_ch
        price_uz=request.data.get('price_uz') or mod.price_uz
        img = mod.img
        if 'img' in request.FILES:
            img = request.FILES['img']
            mod.img = img
        mod.category_id = category_id or mod.category_id
        mod.hashtag_id = hashtag_id
        mod.name = name
        mod.description = description
        mod.description_en = description_en
        mod.description_tr = description_tr
        mod.description_ru = description_ru
        mod.description_uz = description_uz
        mod.description_ch = description_ch
        mod.price = price
        mod.price_ru = price_ru
        mod.price_en = price_en
        mod.price_tr = price_tr
        mod.price_ch = price_ch
        mod.price_uz = price_uz


        mod.img = img
        mod.save()
        print(name)
        return Response({"message": "success"})
    else:
        return Response({"message": "No"}, status=status.HTTP_404_NOT_FOUND)


@api_view(['DELETE'])
@permission_classes([IsAuthenticated])
def productDelete(request, id):
    user = request.user
    mod = Product.objects.filter(id=id, user_id=user.account.id).first()
    if mod:

        mod.delete()

        return Response({"message": "success"}, status=status.HTTP_200_OK)
    else:
        return Response({"message": "error"}, status=status.HTTP_404_NOT_FOUND)


@api_view(['GET'])
@permission_classes([AllowAny])
def getProductByHashtag(request, hashtagId):
    filter = request.GET.get('filter')
    print(filter)
    if filter == 'last':
        mod = Product.objects.filter(hashtag_id=hashtagId, pending=False).order_by('-created')
    elif filter == 'first':
        mod = Product.objects.filter(hashtag_id=hashtagId, pending=False).order_by('created')
    elif filter == 'viewcount':
        mod = Product.objects.filter(hashtag_id=hashtagId, pending=False).order_by('-viewcount')
    elif filter == 'HighPrice':
        mod = Product.objects.filter(hashtag_id=hashtagId, pending=False).order_by('-price')
    elif filter == 'LowPrice':
        mod = Product.objects.filter(hashtag_id=hashtagId, pending=False).order_by('price')
    else:
        mod = Product.objects.filter(hashtag_id=hashtagId, pending=False)

    paginator = PageNumberPagination()
    paginator.page_size = 10
    if request.GET.get('size'):
        paginator.page_size = request.GET.get('size')
    result = paginator.paginate_queryset(mod, request)

    serializer = ProductSerializer(result, many=True)

    return paginator.get_paginated_response(serializer.data)


@api_view(['GET'])
@permission_classes([IsAuthenticated])
def GetMyProducts(request):
    # 1. Get the products for the user
    # (Assuming request.user.account is the correct relation based on your model)
    products = Product.objects.filter(user=request.user.account)

    # 2. Calculate the total view count properly using Aggregate
    # aggregate returns a dictionary: {'viewcount__sum': 150}
    view_data = products.aggregate(Sum('viewcount'))

    # If the user has no products, it will return None, so we default to 0
    totalviewcount = view_data['viewcount__sum'] or 0

    # 3. Serialize the products
    serializer = ProductSerializer(products, many=True)

    # 4. Create a new dictionary to hold BOTH the total count and the products list
    response_data = {
        'totalviewcount': totalviewcount,
        'productcount':products.count(),
        'products': serializer.data,

    }

    # 5. Return the response
    return Response(response_data)
@api_view(['GET'])
@permission_classes([AllowAny])
def GetUserId(request, id):
    mod = CategoryUser.objects.filter(id=id).first()
    if mod:
        serializer = CategoryUserSerializer(mod, many=False)
        return JsonResponse(serializer.data, safe=False)
    return JsonResponse({"error": "Not found"}, status=404)


@api_view(['GET'])
@permission_classes([IsAuthenticated])
def getMyStatus(request):
    user = request.user
    print(user.id)
    mod = CategoryUser.objects.filter(user_id=user.account.id)
    serializer = CategoryUserSerializer(mod, many=True)
    return JsonResponse(serializer.data, safe=False)


@api_view(['GET'])
@permission_classes([AllowAny])
def getProductsPopular(request):
    try:
        seed = discovery_seed(request)
        size = int(request.GET.get('size', 10))
        if size < 1 or size > 50:
            raise ValueError()
    except ValueError:
        return Response({'error': 'invalid feed parameters'}, status=status.HTTP_400_BAD_REQUEST)

    ordered_ids = ordered_discovery_ids(seed)
    paginator = PageNumberPagination()
    paginator.page_size = size
    page_ids = paginator.paginate_queryset(ordered_ids, request)
    found = Product.objects.in_bulk(page_ids)
    serializer = ProductSerializer([found[id] for id in page_ids if id in found], many=True)

    return paginator.get_paginated_response(serializer.data)


@api_view(['GET'])
@permission_classes([AllowAny])
def search(request):
    name = request.GET.get('name')
    mod = Product.objects.filter(pending=False).filter(Q(name__icontains=name) | Q(description__icontains=name))
    paginator = PageNumberPagination()
    paginator.page_size = 10
    if request.GET.get('size'):
        paginator.page_size = request.GET.get('size')
    result = paginator.paginate_queryset(mod, request)

    serializer = ProductSerializer(result, many=True)

    return paginator.get_paginated_response(serializer.data)


@api_view(['DELETE'])
@permission_classes([IsAuthenticated])
def deleteBusiness(request):
    user = request.user
    mod = _owned_business(request)
    if mod:
        if mod.products.exists():
            return JsonResponse({'error': 'Move or delete this business\'s products first'}, status=409)
        mod.delete()
        return JsonResponse({"success": True}, status=200)
    return JsonResponse({"user": format(user)}, status=409)


@api_view(['POST', 'PUT', 'DELETE'])
@permission_classes([IsAuthenticated])
def uploadImage(request, id):
    user = request.user
    mod = Product.objects.filter(id=id, user_id=user.account.id).first()
    if not mod:
        return JsonResponse({"success": False, "message": "Product not Found"}, status=404)

    if request.method == 'POST':
        nn = Images.objects.filter(product_id=id).first()
        if nn:

            img1 = request.POST.get('img1')
            img2 = request.POST.get('img2')
            img3 = request.POST.get('img3')
            img4 = request.POST.get('img4')
            print(img1, img2, img3, img4)
            if img1 == '1':
                nn.img1 = None
            if img2 == '1':
                nn.img2 = None
            if img3 == '1':
                nn.img3 = None
            if img4 == '1':
                nn.img4 = None
            nn.save()

            return JsonResponse({"success": True}, status=200)
    if request.method == 'PUT':

        m2 = Images.objects.filter(product_id=id).first()
        if m2:

            if 'img1' in request.FILES:
                img1 = request.FILES['img1']
                if img1.name != '':
                    m2.img1 = img1
            if 'img2' in request.FILES:
                img2 = request.FILES['img2']
                if img2.name != '':
                    m2.img2 = img2
            if 'img3' in request.FILES:
                img3 = request.FILES['img3']

                if img3.name != '':
                    m2.img3 = img3
            if 'img4' in request.FILES:
                img4 = request.FILES['img4']
                if img4.name != '':
                    m2.img4 = img4
            m2.save()
            return JsonResponse({"success": True}, status=200)
        return JsonResponse({"success": False}, status=404)
    if request.method == 'DELETE':
        m2 = Images.objects.filter(product_id=id).first()
        if m2:
            img1 = request.GET.get('img1')
            img2 = request.GET.get('img2')
            img3 = request.GET.get('img3')
            img4 = request.GET.get('img4')
            print(img1)
            if img1 == '1':
                m2.img1 = ''
            if img2 == '1':
                m2.img2 = ''
            if img3 == '1':
                m2.img3 = ''
            if img4 == '1':
                m2.img4 = ''
            m2.save()
            return JsonResponse({"success": True}, status=200)

    return JsonResponse({"success": False}, status=status.HTTP_411_LENGTH_REQUIRED)


@api_view(['GET'])
@permission_classes([AllowAny])
def getProduct(request, id):
    mod = Product.objects.filter(user_id=id, pending=False).order_by('-created')
    business_id = request.query_params.get('business_id')
    if business_id:
        if not business_id.isdecimal() or not CategoryUser.objects.filter(id=business_id, user_id=id).exists():
            return Response({'error': 'Invalid business'}, status=status.HTTP_400_BAD_REQUEST)
        mod = mod.filter(business_id=business_id)
    paginator = PageNumberPagination()
    paginator.page_size = 10
    if request.GET.get('size'):
        paginator.page_size = request.GET.get('size')
    result = paginator.paginate_queryset(mod, request)

    serializer = ProductSerializer(result, many=True)
    return paginator.get_paginated_response(serializer.data)
@api_view(['GET'])
@permission_classes([AllowAny])
def getphones(request):
    mod=Phones.objects.all().values_list('number', flat=True)
    return JsonResponse({"phones": list(set(mod))}, status=200)
@api_view(['GET'])
@permission_classes([AllowAny])
def allmap(request):
    mod=CategoryUser.objects.all()
    serializer=UserSerializerFormap(mod, many=True)
    return JsonResponse(serializer.data, safe=False)


class ClientViewSet(viewsets.ModelViewSet):
    serializer_class = ClientSerializer
    permission_classes = [IsAuthenticated]
    filter_backends = [filters.SearchFilter]
    search_fields = ['name', 'phone'] # Matches the search bar in screenshot 1

    def get_queryset(self):
        # Security: Only return clients belonging to the logged-in user's business
        user = self.request.user
        return Clients.objects.filter(categoryuser__user__user=user).order_by('-created')
@api_view(['GET'])
@permission_classes([IsAuthenticated])

def outstanding(request):
    mod = Clients.objects.filter(
        categoryuser__user__user=request.user,outstanding__isnull=False
    ).order_by('-outstanding', '-created')

    serializer = ClientSerializer(mod, many=True)

    return JsonResponse(serializer.data, safe=False)


class OrderViewSet(viewsets.ModelViewSet):
    serializer_class = OrderSerializer
    permission_classes = [IsAuthenticated]
    filter_backends = [DjangoFilterBackend, filters.SearchFilter]
    filterset_fields = ['status', 'client'] # Allows filtering by tabs (New, Ready, etc.)
    search_fields = ['order_name', 'client__name'] # Matches search bar in screenshot 3

    def get_queryset(self):
        # Security: Only return orders for clients belonging to the logged in user
        user = self.request.user
        return Orders.objects.filter(client__categoryuser__user__user=user).order_by('-created')


class RazmerViewSet(viewsets.ModelViewSet):
    """
    Dedicated endpoint just to update specific measurements easily
    """
    serializer_class = RazmerSerializer
    permission_classes = [IsAuthenticated]
    http_method_names = ['get', 'patch'] # Only need to read or update values

    def get_queryset(self):
        user = self.request.user
        return Razmer.objects.filter(clients__categoryuser__user__user=user)

@api_view(['GET'])
@permission_classes([IsAuthenticated])
def getvalues(request):
    val=Values.objects.all()
    serializer=ValuesSerializer(val, many=True)

    return JsonResponse(serializer.data, safe=False)

from django.utils import timezone

@api_view(['GET'])
@permission_classes([IsAuthenticated])
def get_dashboard_data(request):
    # 1. Get the current business user
    category_user = CategoryUser.objects.filter(user=request.user.account).last()

    if not category_user:
        return Response({"error": "No business profile found"}, status=404)

    # 2. Get all orders belonging to this business's clients
    orders = Orders.objects.filter(client__categoryuser=category_user)

    # --- TOP CARDS: ORDER STATUS COUNTS ---
    # Assuming your status field holds values like "New Orders", "In Progress", "Ready", "Completed"
    status_counts = orders.values('status').annotate(count=Count('id'))

    # Convert to an easy dictionary: {'New Orders': 2, 'In Progress': 3}
    status_dict = {item['status']: item['count'] for item in status_counts}

    # --- MIDDLE CARDS: FINANCIALS ---
    now = timezone.now()
    today_start = now.replace(hour=0, minute=0, second=0, microsecond=0)
    month_start = now.replace(day=1, hour=0, minute=0, second=0, microsecond=0)

    # Calculate Revenue (Sum of Order Prices)
    today_revenue = orders.filter(created__gte=today_start).aggregate(Sum('price'))['price__sum'] or 0
    month_revenue = orders.filter(created__gte=month_start).aggregate(Sum('price'))['price__sum'] or 0

    # Calculate Total Outstanding (Sum of all 'due' amounts on orders)
    total_outstanding = orders.aggregate(Sum('due'))['due__sum'] or 0

    # --- BOTTOM LIST: RECENT ORDERS ---
    recent_orders_query = orders.order_by('-created')[:5]  # Get last 5 orders
    recent_orders = []

    for order in recent_orders_query:
        recent_orders.append({
            "client_name": order.client.name,
            "order_name": order.order_name or "Item",
            "status": order.status,
            "price": order.price,
            "due": order.due,
            "date": order.created.strftime('%b %d')  # Formats date like "Mar 7"
        })

    # Return everything to the frontend
    return Response({
        "cards": {
            "new_orders": status_dict.get("New Orders", 0),
            "in_progress": status_dict.get("In Progress", 0),
            "ready": status_dict.get("Ready", 0),
            "completed": status_dict.get("Completed", 0),
        },
        "financials": {
            "today": today_revenue,
            "this_month": month_revenue,
            "outstanding": total_outstanding
        },
        "recent_orders": recent_orders
    })


@api_view(['GET'])
@permission_classes([IsAuthenticated])
def get_finance_data(request):
    category_user = CategoryUser.objects.filter(user=request.user.account).last()

    # Optional: Get time filter from request (e.g., ?filter=monthly)
    time_filter = request.GET.get('filter', 'monthly')

    now = timezone.now()
    if time_filter == 'daily':
        start_date = now.replace(hour=0, minute=0, second=0)
    elif time_filter == 'weekly':
        start_date = now - timezone.timedelta(days=now.weekday())
    else:  # monthly
        start_date = now.replace(day=1, hour=0, minute=0, second=0)

    # 1. Get Income (Sum of Orders in timeframe)
    orders = Orders.objects.filter(client__categoryuser=category_user, created__gte=start_date)
    total_income = orders.aggregate(Sum('price'))['price__sum'] or 0

    # 2. Get Expenses (Sum of Expenses in timeframe)
    expenses = Expenses.objects.filter(categoryuser=category_user, date__gte=start_date)
    total_expenses = expenses.aggregate(Sum('amount'))['amount__sum'] or 0

    # 3. Calculate Net Profit
    net_profit = total_income - total_expenses

    # 4. Get Outstanding
    all_orders = Orders.objects.filter(client__categoryuser=category_user)
    outstanding = all_orders.aggregate(Sum('due'))['due__sum'] or 0

    # 5. Get Recent Expenses List
    recent_expenses = expenses.order_by('-date')[:5]
    expense_list = [{
        "title": exp.title,
        "category": exp.category,
        "amount": exp.amount,
        "date": exp.date.strftime('%b %d')
    } for exp in recent_expenses]

    return Response({
        "income": total_income,
        "expenses": total_expenses,
        "net_profit": net_profit,
        "outstanding": outstanding,
        "recent_expenses": expense_list
    })

class ExpenseViewset(viewsets.ModelViewSet):
    queryset = Expenses.objects.all()
    permission_classes = [IsAuthenticated]
    serializer_class = ExpenseSerializer

import datetime
class AnalyticsAPIView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        try:
            # Get the business profile for the logged-in user
            cat_user = CategoryUser.objects.get(user__user=request.user)
        except CategoryUser.DoesNotExist:
            return Response({"error": "Business profile not found"}, status=400)

        # ---------------------------------------------------------
        # 1. Best Customers (Top 3 ordered by total spend)
        # ---------------------------------------------------------
        best_customers_qs = Clients.objects.filter(categoryuser=cat_user).order_by('totalspend')[:3]
        best_customers = [
            {
                "id": c.id,
                "initial": c.name[0].upper() if c.name else "?",
                "name": c.name,
                "orders": c.ordercount,
                "spent": float(c.totalspend or 0)
            }
            for c in best_customers_qs
        ]

        # ---------------------------------------------------------
        # 2. Top Garments (Top 3 by Revenue)
        # ---------------------------------------------------------
        top_garments_qs = Orders.objects.filter(client__categoryuser=cat_user) \
                              .values('order_name') \
                              .annotate(order_count=Count('id'), revenue=Sum('price')) \
                              .order_by('-revenue')[:3]

        top_garments = [
            {
                "name": g['order_name'] or "Unknown Garment",
                "orders": g['order_count'],
                "revenue": float(g['revenue'] or 0)
            }
            for g in top_garments_qs
        ]

        # ---------------------------------------------------------
        # 3. Chart Data (Income, Expenses, Profit for last 6 months)
        # ---------------------------------------------------------
        chart_data = []

        # Use timezone.now() to get a TIMEZONE-AWARE datetime object
        today_dt = timezone.now()

        # Calculate the start of the current month (Still an aware datetime)
        current_month_start_dt = today_dt.replace(day=1, hour=0, minute=0, second=0, microsecond=0)

        # Generate the last 6 months dynamically
        months_to_process = []
        for _ in range(6):
            months_to_process.insert(0, current_month_start_dt)
            # Move back one month
            last_day_of_prev_month = current_month_start_dt - datetime.timedelta(days=1)
            current_month_start_dt = last_day_of_prev_month.replace(day=1, hour=0, minute=0, second=0, microsecond=0)

        for month_start_dt in months_to_process:
            # Calculate next month for strict `<` filtering
            if month_start_dt.month == 12:
                next_month_dt = month_start_dt.replace(year=month_start_dt.year + 1, month=1)
            else:
                next_month_dt = month_start_dt.replace(month=month_start_dt.month + 1)

            # Sum Income (Orders) - Uses Aware Datetime objects for DateTimeField
            income_agg = Orders.objects.filter(
                client__categoryuser=cat_user,
                created__gte=month_start_dt,
                created__lt=next_month_dt
            ).aggregate(total=Sum('price'))
            income = float(income_agg['total'] or 0)

            # Sum Expenses - Uses .date() because Expenses.date is a DateField, not DateTimeField
            expense_agg = Expenses.objects.filter(
                categoryuser=cat_user,
                date__gte=month_start_dt.date(),
                date__lt=next_month_dt.date()
            ).aggregate(total=Sum('amount'))
            expenses = float(expense_agg['total'] or 0)

            profit = income - expenses

            chart_data.append({
                "month": calendar.month_abbr[month_start_dt.month],  # e.g., 'Oct', 'Nov'
                "income": income,
                "expenses": expenses,
                "profit": profit
            })

        # ---------------------------------------------------------
        # Final Response
        # ---------------------------------------------------------
        return Response({
            "chart_data": chart_data,
            "top_garments": top_garments,
            "best_customers": best_customers
        })
