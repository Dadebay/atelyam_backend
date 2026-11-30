from django.urls import path, include
from rest_framework.routers import DefaultRouter
from rest_framework_simplejwt.views import TokenObtainPairView

from mobile.views import *
from mobile.visit_events import record_visits

router = DefaultRouter()

router.register(r'clients', ClientViewSet, basename='client')
router.register(r'orders', OrderViewSet, basename='order')
router.register(r'measurements', RazmerViewSet, basename='measurement')
router.register('expenses',ExpenseViewset,basename='expense')
urlpatterns = [
    path('', include(router.urls)),
    path('activity/', app_activity, name='app_activity'),
    path('visits/', record_visits, name='record_visits'),
    path('products/<int:id>/interaction/', product_interaction, name='product_interaction'),
    path('my/favorites/', my_favorites, name='my_favorites'),
    path('signup/', SignUp, name='signup'),
    path('login/', login, name='login'),
    path('auth/', auth, name='auth'),
    path('sms/', sms, name='sms'),
    path('uzsms/', uzsms, name='uzsms'),
    path('cats/', cats, name='cats'),
    path('cats_id/<int:id>/', cats_id, name="cats_id"),
    path('products/<int:id>/<int:pk>/', products, name="products"),
    path('banners/', banners, name="banners"),
    path('hashtags/', hashtags, name="hashtags"),
    path('about/', about, name='about'),
    path('images/<int:id>/', images, name="images"),
    path('createUser/', create_business, name="createUser"),
    path('uploadProducts/', uploadProducts, name="uploadProducts"),
    path('hashtagId/<int:id>/', hashtagId, name="hashtagId"),
    path('getUsers/', getUser, name="getUser"),
    path('getPopular/', getPopular, name="getPopular"),
    path('product/<int:id>/', product, name="product"),
    path('productUpdate/<int:id>/', productUpdate, name="productUpdate"),
    path('productDelete/<int:id>/', productDelete, name="productDelete"),
    path('updateBusiness/', updateBusiness, name="updateBusiness"),
    path('getUserById/<int:pk>/', getUserById, name="getUserById"),
    path('getProductByHashtag/<int:hashtagId>/', getProductByHashtag, name="getProductByHashtag"),
    path('GetMyProducts/', GetMyProducts, name="getMyProducts"),
    path('GetUserId/<int:id>/', GetUserId, name="getUserId"),
    path('getMyStatus/', getMyStatus, name="getMyStatus"),
    path('getProductsPopular/', getProductsPopular, name="getProductsPopular"),
    path('deleteBusiness/', deleteBusiness, name="deleteBusiness"),
    path('uploadImage/<int:id>/', uploadImage, name="uploadImage"),
    path('getProduct/<int:id>/', getProduct, name="getProduct"),
    path('search/', search, name='search'),
    path('getphones/', getphones, name='getphones'),
    path('allmap/', allmap, name='allmap'),
    path('getvalues/', getvalues, name='getvalues'),
    path('get_dashboard_data/', get_dashboard_data, name='get_dashboard_data'),
    path('get_finance_data/', get_finance_data, name='get_finance_data'),
    path('analytics/', AnalyticsAPIView.as_view(), name='analytics'),
    path('outstanding/', outstanding, name='outstanding'),

]
