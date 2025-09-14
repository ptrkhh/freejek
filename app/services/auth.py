import logging
from typing import Tuple, Optional
from ..core import db
from ..models import Rider

logger = logging.getLogger(__name__)

class AuthService:
    def rider_signup(self, email: str) -> bool:
        with db.session() as session:
            existing = session.query(Rider).filter(Rider.email == email).first()
            if existing:
                return False
            
            rider = Rider(email=email)
            session.add(rider)
            return True
    
    def rider_request_otp(self, email: str) -> bool:
        try:
            # Implementation would send OTP via email/SMS
            logger.info(f"OTP requested for {email}")
            return True
        except Exception as e:
            logger.error(f"Failed to send OTP: {e}")
            return False
    
    def rider_verify_otp(self, email: str, otp: str, password: str) -> Tuple[Optional[str], Optional[str]]:
        try:
            # Implementation would verify OTP and generate tokens
            # For now, return mock tokens
            access_token = f"access_token_for_{email}"
            refresh_token = f"refresh_token_for_{email}"
            return access_token, refresh_token
        except Exception as e:
            logger.error(f"OTP verification failed: {e}")
            return None, None
    
    def refresh_token(self, refresh_token: str) -> Tuple[Optional[str], Optional[str]]:
        try:
            # Implementation would validate and refresh tokens
            new_access_token = f"new_{refresh_token}"
            new_refresh_token = f"new_refresh_{refresh_token}"
            return new_access_token, new_refresh_token
        except Exception as e:
            logger.error(f"Token refresh failed: {e}")
            return None, None