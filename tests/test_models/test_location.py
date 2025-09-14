import pytest
from app.models import Location

def test_location_creation():
    loc = Location(lat=-6.2088, lon=106.8456)
    assert loc.lat == -6.2088
    assert loc.lon == 106.8456

def test_location_as_list():
    loc = Location(lat=-6.2088, lon=106.8456)
    assert loc.as_list() == [-6.2088, 106.8456]
    assert loc.as_list(reversed=True) == [106.8456, -6.2088]

def test_location_is_zero():
    zero_loc = Location(lat=0.0, lon=0.0)
    non_zero_loc = Location(lat=-6.2088, lon=106.8456)
    
    assert zero_loc.is_zero() is True
    assert non_zero_loc.is_zero() is False

def test_location_distance():
    loc1 = Location(lat=-6.2088, lon=106.8456)
    loc2 = Location(lat=-6.2188, lon=106.8556)
    
    distance = loc1.distance_to(loc2)
    assert distance > 0
    assert isinstance(distance, float)