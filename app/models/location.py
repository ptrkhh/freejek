from math import radians, cos, sin, atan2, sqrt
from typing import List, Tuple
from pydantic import BaseModel

class Location(BaseModel):
    lat: float
    lon: float

    def as_list(self, reversed: bool = False) -> List[float]:
        return [self.lon, self.lat] if reversed else [self.lat, self.lon]

    def as_tuple(self, reversed: bool = False) -> Tuple[float, float]:
        return (self.lon, self.lat) if reversed else (self.lat, self.lon)

    def is_zero(self) -> bool:
        return self.lat == 0.0 and self.lon == 0.0

    def distance_to(self, other: "Location") -> float:
        lat1, lon1, lat2, lon2 = radians(self.lat), radians(self.lon), radians(other.lat), radians(other.lon)
        dlat, dlon = lat2 - lat1, lon2 - lon1
        a = sin(dlat / 2) ** 2 + cos(lat1) * cos(lat2) * sin(dlon / 2) ** 2
        c = 2 * atan2(sqrt(a), sqrt(1 - a))
        return 6371000 * c