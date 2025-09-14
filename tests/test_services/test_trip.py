import pytest
from app.services import TripService
from app.models import Location

def test_calculate_fare():
    service = TripService()
    pickup = Location(lat=-6.2088, lon=106.8456)
    dropoff = Location(lat=-6.2188, lon=106.8556)
    
    fare = service.calculate_fare(pickup, dropoff)
    assert fare >= service.BASE_PRICE
    assert isinstance(fare, int)

def test_calculate_fare_with_vehicle_class():
    service = TripService()
    pickup = Location(lat=-6.2088, lon=106.8456)
    dropoff = Location(lat=-6.2188, lon=106.8556)
    
    fare_class1 = service.calculate_fare(pickup, dropoff, vehicle_class=1)
    fare_class2 = service.calculate_fare(pickup, dropoff, vehicle_class=2)
    
    assert fare_class2 > fare_class1

def test_calculate_fare_zero_distance():
    service = TripService()
    location = Location(lat=-6.2088, lon=106.8456)
    
    fare = service.calculate_fare(location, location)
    assert fare == service.BASE_PRICE