import firebase_admin
from firebase_admin import credentials, messaging
from django.conf import settings
from concurrent.futures import ThreadPoolExecutor

if not firebase_admin._apps:
    cred = credentials.Certificate(settings.PUSH_NOTIFICATIONS_SETTINGS["FCM_CREDENTIAL_FILE"])
    firebase_admin.initialize_app(cred)


def send_notification(registration_ids, title, body, data=None):
    print(registration_ids)
    message = messaging.MulticastMessage(
        notification=messaging.Notification(title=title, body=body),
        data=data,
        tokens=registration_ids,
    )
    with ThreadPoolExecutor(max_workers=5) as executor:  # Ensure max_workers is greater than 0
        response = executor.submit(messaging.send_each_for_multicast, message)
    return response.result()


    # Example usage:
    # registration_ids = ["device_token_1", "device_token_2"]
    # title = "Notification Title"
    # body = "Notification Body"
    # data = {"key": "value"}
    # response = send_notification(registration_ids, title, body, data)
    # print(response)