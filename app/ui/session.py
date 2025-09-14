import streamlit as st
from typing import Optional
from ..services import AuthService, TripService, LocationService

class SessionManager:
    def __init__(self):
        self._init_services()
        self._init_session_state()
    
    def _init_services(self):
        if "auth_service" not in st.session_state:
            st.session_state.auth_service = AuthService()
        if "trip_service" not in st.session_state:
            st.session_state.trip_service = TripService()
        if "location_service" not in st.session_state:
            st.session_state.location_service = LocationService()
    
    def _init_session_state(self):
        defaults = {
            "access_token": None,
            "refresh_token": None,
            "user_email": None
        }
        
        for key, value in defaults.items():
            if key not in st.session_state:
                st.session_state[key] = value
    
    @property
    def auth_service(self) -> AuthService:
        return st.session_state.auth_service
    
    @property
    def trip_service(self) -> TripService:
        return st.session_state.trip_service
    
    @property
    def location_service(self) -> LocationService:
        return st.session_state.location_service
    
    def is_authenticated(self) -> bool:
        return st.session_state.access_token is not None
    
    def login(self, email: str, access_token: str, refresh_token: str):
        st.session_state.access_token = access_token
        st.session_state.refresh_token = refresh_token
        st.session_state.user_email = email
    
    def logout(self):
        keys_to_clear = ["access_token", "refresh_token", "user_email"]
        for key in keys_to_clear:
            if key in st.session_state:
                del st.session_state[key]
    
    def get_user_email(self) -> Optional[str]:
        return st.session_state.get("user_email")

session_manager = SessionManager()