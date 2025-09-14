from typing import List, Optional
from uuid import UUID
from ..core import db
from ..models import Trip, Location, TripStatus

class TripService:
    BASE_PRICE = 5000
    DISTANCE_PRICE_PER_KM = 5000
    
    def calculate_fare(self, pickup: Location, dropoff: Location, vehicle_class: int = 1) -> int:
        distance_km = pickup.distance_to(dropoff) / 1000
        base_fare = self.BASE_PRICE + int(self.DISTANCE_PRICE_PER_KM * distance_km)
        class_multiplier = 1.5 ** (vehicle_class - 1)
        return int(base_fare * class_multiplier)
    
    def create_trip(self, rider_id: UUID, pickup: Location, dropoff: Location, 
                   passenger_count: int, vehicle_class: int = 1, request: str = None) -> UUID:
        with db.session() as session:
            # Check for active trips
            active_trip = session.query(Trip).filter(
                Trip.rider_id == rider_id,
                Trip.completed_at.is_(None),
                Trip.canceled_at.is_(None)
            ).first()
            
            if active_trip:
                raise ValueError("Active trip already exists")
            
            fare = self.calculate_fare(pickup, dropoff, vehicle_class)
            
            trip = Trip(
                rider_id=rider_id,
                pickup_lat=pickup.lat,
                pickup_lon=pickup.lon,
                dropoff_lat=dropoff.lat,
                dropoff_lon=dropoff.lon,
                fare=fare,
                passenger=passenger_count,
                vehicle_class=vehicle_class,
                request=request
            )
            
            session.add(trip)
            session.flush()
            return trip.id
    
    def get_rider_active_trip(self, rider_id: UUID) -> Optional[Trip]:
        with db.session() as session:
            return session.query(Trip).filter(
                Trip.rider_id == rider_id,
                Trip.completed_at.is_(None),
                Trip.canceled_at.is_(None)
            ).first()
    
    def get_trip_history(self, rider_id: UUID) -> List[Trip]:
        with db.session() as session:
            return session.query(Trip).filter(Trip.rider_id == rider_id).all()
    
    def cancel_trip(self, trip_id: UUID) -> bool:
        with db.session() as session:
            trip = session.get(Trip, trip_id)
            if not trip or trip.status != TripStatus.CREATED:
                return False
            
            import datetime
            trip.canceled_at = datetime.datetime.now(datetime.timezone.utc)
            return True