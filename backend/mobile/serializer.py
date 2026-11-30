from rest_framework import serializers

from mobile.models import Otps, CategoryTitle, CategoryUser, Product, Banners, Hashtags, AboutUs, Images, Uzotps, \
    Clients, Orders, Razmer, Values, Expenses


class OtpSerializer(serializers.ModelSerializer):
    class Meta:
        model = Otps
        fields = ['phone', 'otp']


class UZOtpSerializer(serializers.ModelSerializer):
    class Meta:
        model = Uzotps
        fields = ['phone', 'otp']


class CategoryTitleSerial(serializers.ModelSerializer):
    class Meta:
        model = CategoryTitle
        fields = '__all__'


class CategoryUserSerializer(serializers.ModelSerializer):
    class Meta:
        model = CategoryUser
        fields = '__all__'


class UserSerializerFormap(serializers.ModelSerializer):
    class Meta:
        model = CategoryUser
        fields = ['user', 'businessName', 'lat', 'long', 'back_photo']


class ProductSerializer(serializers.ModelSerializer):
    class Meta:
        model = Product

        fields = '__all__'


class BannersSerializer(serializers.ModelSerializer):
    class Meta:
        model = Banners
        fields = '__all__'


class HashtagSerializer(serializers.ModelSerializer):
    class Meta:
        model = Hashtags
        fields = '__all__'


class AboutSerializer(serializers.ModelSerializer):
    class Meta:
        model = AboutUs
        fields = '__all__'


class ImageSerializer(serializers.ModelSerializer):
    class Meta:
        model = Images
        fields = '__all__'


class ProducImagetSerializer(serializers.ModelSerializer):
    class Meta:
        model = Product
        fields = ['img']


import json


class RazmerSerializer(serializers.ModelSerializer):
    class Meta:
        model = Razmer
        fields = '__all__'
        read_only_fields = ['name']


class ClientSerializer(serializers.ModelSerializer):
    # This is for reading the measurements (GET request)
    measurements = RazmerSerializer(source='razmer_set', many=True, read_only=True)

    # NEW: This is for writing measurements during creation/updates (POST/PUT request)
    new_measurements = serializers.JSONField(write_only=True, required=False)

    class Meta:
        model = Clients
        fields = [
            'id', 'categoryuser', 'name', 'phone',
            'outstanding', 'totalspend', 'ordercount',
            'created', 'measurements', 'new_measurements'
        ]
        read_only_fields = ['categoryuser', 'outstanding', 'totalspend', 'ordercount']

    def create(self, validated_data):
        # 1. Extract the measurements data before saving the client
        measurements_data = validated_data.pop('new_measurements', [])

        # 2. Assign the logged-in user's CategoryUser
        request = self.context.get('request')
        category_user = CategoryUser.objects.get(user__user=request.user)
        validated_data['categoryuser'] = category_user

        # 3. Save the client (This triggers your model's save() method which creates empty Razmers)
        client = super().create(validated_data)

        # 4. Handle incoming measurements (convert from string if sent via FormData)
        if isinstance(measurements_data, str):
            try:
                measurements_data = json.loads(measurements_data)
            except json.JSONDecodeError:
                measurements_data = []

        # 5. Update the automatically created Razmer objects with the provided values
        for measurement in measurements_data:
            name = measurement.get('name')
            # name_en = measurement.get('name_en')
            # name_ru = measurement.get('name_ru')
            # name_ch = measurement.get('name_ch')
            # name_uz = measurement.get('name_uz')
            # name_tr = measurement.get('name_tr')
            value = measurement.get('value')
            if name and value:
                Razmer.objects.filter(clients=client, name=name).update(value=value)

        return client

    def update(self, instance, validated_data):
        measurements_data = validated_data.pop('new_measurements', [])

        # Update client basic info and image
        instance = super().update(instance, validated_data)

        # Update measurements logic
        if isinstance(measurements_data, str):
            try:
                measurements_data = json.loads(measurements_data)
            except json.JSONDecodeError:
                measurements_data = []

        for measurement in measurements_data:
            name = measurement.get('name')
            name_en = measurement.get('name_en')
            name_ru = measurement.get('name_ru')
            name_ch = measurement.get('name_ch')
            name_uz = measurement.get('name_uz')
            name_tr = measurement.get('name_tr')
            value = measurement.get('value')
            if name and value:
                # Use update_or_create just in case the measurement didn't exist
                Razmer.objects.update_or_create(
                    clients=instance,
                    name=name,
                    name_en=name_en,
                    name_ru=name_ru,
                    name_ch=name_ch,
                    name_uz=name_uz,
                    name_tr=name_tr,
                    defaults={'value': value}
                )

        return instance


class OrderSerializer(serializers.ModelSerializer):
    client_name = serializers.CharField(source='client.name', read_only=True)

    class Meta:
        model = Orders
        fields = ['id', 'client', 'client_name', 'created', 'price', 'due', 'order_name', 'status','image']


class ValuesSerializer(serializers.ModelSerializer):
    class Meta:
        model = Values
        fields = '__all__'
class ExpenseSerializer(serializers.ModelSerializer):
    class Meta:
        model = Expenses
        fields = '__all__'
