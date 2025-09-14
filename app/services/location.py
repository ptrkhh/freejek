from ..models import Location
from ..core import settings

class LocationService:
    def __init__(self):
        self.current_location = Location(lat=settings.DEFAULT_LAT, lon=settings.DEFAULT_LON)
        self.initial_location = Location(lat=settings.DEFAULT_LAT, lon=settings.DEFAULT_LON)
    
    def update_location(self, location: Location) -> bool:
        if not location.is_zero():
            self.current_location = location
            if self.initial_location.is_zero():
                self.initial_location = location
            return True
        return False
    
    def get_current_location(self) -> Location:
        return self.current_location
    
    def get_initial_location(self) -> Location:
        return self.initial_location
    
