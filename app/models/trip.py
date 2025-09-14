import datetime
import uuid
from enum import Enum
from typing import Optional
from sqlmodel import Field, SQLModel
from .location import Location

class TripStatus(Enum):
    CREATED = "created"
    ACCEPTED = "accepted"
    STARTED = "started"
    COMPLETED = "completed"
    CANCELED = "canceled"

class Trip(SQLModel, table=True):
    __tablename__ = "trip"
    
    id: uuid.UUID = Field(default_factory=uuid.uuid4, primary_key=True)
    rider_id: uuid.UUID = Field(foreign_key="rider.id")
    driver_id: Optional[uuid.UUID] = Field(default=None, foreign_key="driver.id")
    vehicle_id: Optional[uuid.UUID] = Field(default=None, foreign_key="vehicle_unit.id")
    
    pickup_lat: float
    pickup_lon: float
    dropoff_lat: float
    dropoff_lon: float
    
    fare: int
    passenger: int
    vehicle_class: int
    vehicle_color: Optional[str] = None
    vehicle_plate: Optional[str] = None
    vehicle_make: Optional[str] = None
    vehicle_model: Optional[str] = None
    
    request: Optional[str] = None
    comment_from_rider: Optional[str] = None
    comment_from_driver: Optional[str] = None
    rate_from_rider: Optional[int] = None
    rate_from_driver: Optional[int] = None
    
    created_at: datetime.datetime = Field(default_factory=lambda: datetime.datetime.now(datetime.timezone.utc))
    accepted_at: Optional[datetime.datetime] = None
    started_at: Optional[datetime.datetime] = None
    completed_at: Optional[datetime.datetime] = None
    canceled_at: Optional[datetime.datetime] = None
    updated_at: datetime.datetime = Field(default_factory=lambda: datetime.datetime.now(datetime.timezone.utc))
    
    @property
    def pickup_location(self) -> Location:
        return Location(lat=self.pickup_lat, lon=self.pickup_lon)
    
    @property
    def dropoff_location(self) -> Location:
        return Location(lat=self.dropoff_lat, lon=self.dropoff_lon)
    
    @property
    def status(self) -> TripStatus:
        if self.canceled_at:
            return TripStatus.CANCELED
        if self.completed_at:
            return TripStatus.COMPLETED
        if self.started_at:
            return TripStatus.STARTED
        if self.accepted_at:
            return TripStatus.ACCEPTED
        return TripStatus.CREATED