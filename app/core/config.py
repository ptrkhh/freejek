import os
from dotenv import load_dotenv

load_dotenv()

class Settings:
    POSTGRES_URL: str = os.getenv("POSTGRES_URL", "")
    SUPABASE_URL: str = os.getenv("SUPABASE_URL", "")
    SUPABASE_KEY: str = os.getenv("SUPABASE_KEY", "")
    JWT_SECRET: str = os.getenv("JWT_SECRET", "")
    
    PING_DELAY_IDLE: int = int(os.getenv("PING_DELAY_IDLE", "15"))
    DB_POOL_SIZE: int = int(os.getenv("DB_POOL_SIZE", "5"))
    DB_MAX_OVERFLOW: int = int(os.getenv("DB_MAX_OVERFLOW", "10"))
    
    DEFAULT_LAT: float = -6.2088
    DEFAULT_LON: float = 106.8456
    
    @classmethod
    def validate(cls) -> bool:
        required = ["POSTGRES_URL", "SUPABASE_URL", "SUPABASE_KEY", "JWT_SECRET"]
        return all(getattr(cls, var) for var in required)

settings = Settings()