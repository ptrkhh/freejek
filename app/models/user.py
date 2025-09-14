import datetime
import uuid
from typing import Optional
from sqlmodel import Field, SQLModel

class Rider(SQLModel, table=True):
    __tablename__ = "rider"
    
    id: uuid.UUID = Field(default_factory=uuid.uuid4, primary_key=True)
    email: str = Field(unique=True)
    phone: Optional[str] = None
    name: Optional[str] = None
    photo_profile: Optional[str] = None
    is_verified: bool = Field(default=False)
    created_at: datetime.datetime = Field(default_factory=lambda: datetime.datetime.now(datetime.timezone.utc))
    updated_at: datetime.datetime = Field(default_factory=lambda: datetime.datetime.now(datetime.timezone.utc))

class Driver(SQLModel, table=True):
    __tablename__ = "driver"
    
    id: uuid.UUID = Field(default_factory=uuid.uuid4, primary_key=True)
    email: str = Field(unique=True)
    phone: Optional[str] = None
    name: Optional[str] = None
    photo_profile: Optional[str] = None
    is_verified: bool = Field(default=False)
    last_active: Optional[datetime.datetime] = None
    last_deactive: Optional[datetime.datetime] = None
    created_at: datetime.datetime = Field(default_factory=lambda: datetime.datetime.now(datetime.timezone.utc))
    updated_at: datetime.datetime = Field(default_factory=lambda: datetime.datetime.now(datetime.timezone.utc))