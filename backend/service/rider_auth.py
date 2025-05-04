import logging
from typing import Literal

from gotrue.errors import AuthApiError
from jwt import ExpiredSignatureError
from sqlalchemy.exc import NoResultFound
from sqlmodel import Session

from backend.entities.rider import Rider
from backend.repository import Repository


class ServiceRiderAuth:
    def __init__(self, repository: Repository):
        self.repository = repository

    def rider_email_sign_up(self, email: str, session: Session = None) -> None:
        if not session:
            logging.warn("Session was not provided")
        try:
            self.repository.rider.get_by_email(email, session)
        except NoResultFound:
            logging.info(f"Rider {email} signing up")
        else:
            raise FileExistsError(f"Rider {email} already exists")

        self.repository.supabase.auth.sign_in_with_otp({
            'email': email,
            'type': "email",
            'options': {
                # 'email_redirect_to': 'https://example.com/welcome',
            },
        })


    # def rider_email_sign_in(self, email: str, password: str, session: Session = None) -> Tuple[str, str]:
    #     if not session:
    #         logging.warn("Session was not provided")
    #     rider: Rider = self.repository.rider.get_by_email(email, session)
    #     data = self.repository.supabase.auth.sign_in_with_password({
    #         'email': email,
    #         'password': password,
    #     })
    #     # (example removed)
    #     # TODO INSERT AUTH ID
    #     return data.session.access_token, data.session.refresh_token

    def rider_email_otp_request(self, email: str, session: Session = None) -> None:
        self._rider_otp_request(email, "email", session)

    def rider_phone_otp_request(self, phone: str, session: Session = None) -> None:
        # TODO convert to E164
        self._rider_otp_request(phone, "phone", session)

    def _rider_otp_request(self, email_or_phone: str, type: Literal["email", "phone"], session: Session = None) -> None:
        if type == "phone":
            raise NotImplementedError("Phone OTP has not been implemented yet")
        if not session:
            logging.warn("Session was not provided")

        response = self.repository.supabase.auth.sign_in_with_otp({
            type: email_or_phone,
            'type': type,
            'options': {
                # set this to false if you do not want the user to be automatically signed up
                'should_create_user': False,
                # 'email_redirect_to': 'https://example.com/welcome',
            },
        })
        return response

    def rider_phone_otp_verify(self, phone: str, otp: str, password: str, session: Session = None) -> (str, str):
        # TODO convert to E164
        return self._rider_otp_verify(phone, otp, password,"sms", session)

    def rider_email_otp_verify(self, email: str, otp: str, password: str, session: Session = None) -> (str, str):
        return self._rider_otp_verify(email, otp, password, "email", session)

    def _rider_otp_verify(self, email: str, otp: str, password: str, type: str, session: Session = None) -> (str, str):
        if not session:
            logging.warn("Session was not provided")
        is_new_user = False
        try:
            existing_rider = self.repository.rider.get_by_email(email, session)
            if existing_rider.password != password: # TODO do not plaintext
                raise KeyError("WRONG PASSWORD")
        except NoResultFound:
            is_new_user = True
        response = self.repository.supabase.auth.verify_otp({
            'email': email,
            'token': otp,
            'type': type,
        })
        if is_new_user:
            self.repository.rider.insert_one(Rider(
                auth_id=response.user.id,
                email=email,
                password=password,  # TODO do not plaintext
            ), session=session)
        return response.session.access_token, response.session.refresh_token

    def refresh_token(self, refresh_token: str) -> (str, str):
        resp = self.repository.supabase.auth.refresh_session(refresh_token)
        return resp.session.access_token, resp.session.refresh_token
