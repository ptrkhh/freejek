import logging
from contextlib import contextmanager
from supabase import create_client
from sqlmodel import create_engine, Session
from .config import settings

logger = logging.getLogger(__name__)

class Database:
    _postgres_engine = None
    _supabase_client = None
    
    @classmethod
    def get_postgres_engine(cls):
        if cls._postgres_engine is None:
            cls._postgres_engine = create_engine(
                settings.POSTGRES_URL,
                pool_size=settings.DB_POOL_SIZE,
                max_overflow=settings.DB_MAX_OVERFLOW,
                pool_pre_ping=True,
                pool_recycle=1800,
                pool_timeout=10,
                connect_args={"connect_timeout": 10}
            )
        return cls._postgres_engine
    
    @classmethod
    def get_supabase_client(cls):
        if cls._supabase_client is None:
            cls._supabase_client = create_client(settings.SUPABASE_URL, settings.SUPABASE_KEY)
        return cls._supabase_client
    
    @classmethod
    @contextmanager
    def session(cls):
        session = Session(cls.get_postgres_engine())
        try:
            yield session
            session.commit()
        except Exception:
            session.rollback()
            raise
        finally:
            session.close()

db = Database()