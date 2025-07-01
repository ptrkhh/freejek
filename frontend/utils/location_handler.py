import concurrent.futures
import os
import time
import traceback
from typing import Optional
from uuid import UUID

from streamlit_js_eval import get_geolocation

from backend.controller.router import Controller
from entities.latlon import LatLon, latlon_distance_meter
from frontend.utils.token_handler import TokenHandler


class LocationHandler:
    def __init__(self, controller: Controller, token_handler: TokenHandler, location: Optional[LatLon] = None):
        self.controller, self.token_handler = controller, token_handler
        self.current_location: LatLon = LatLon(lat=0, lon=0)
        if location and location.lat and location.lon:
            self.current_location = location
        else:
            self.update(timeout=30)  # allow longer timeout for initialization
        self.initial_location: LatLon = self.current_location
        self.last_update = time.time()
        self.ping_delay_idle = os.environ.get("PING_DELAY_IDLE", 15)
        self.ping_delay_active = os.environ.get("PING_DELAY_ACTIVE", 3)
        self.ping_delay_max = os.environ.get("PING_DELAY_MAX", 300)
        self.ping_distance_min = os.environ.get("PING_DISTANCE_MIN", 10)

    def update_initial_location(self):
        self.update()
        self.initial_location = self.current_location

    def update(self, trip_id: UUID = None, timeout: int = 10):
        try:
            with concurrent.futures.ThreadPoolExecutor(max_workers=1) as executor:
                future = executor.submit(get_geolocation)
                try:
                    location = future.result(timeout=timeout)
                except concurrent.futures.TimeoutError:
                    print(f"get_geolocation() timed out after {timeout} seconds")
                    location = None
            # {'coords': {'accuracy': 119, 'altitude': None, 'altitudeAccuracy': None, 'heading': None, 'latitude': -6.170324666666668, 'longitude': 106.79115449999998, 'speed': None}, 'timestamp': 1743616376830}
            if not (location and "coords" in location):
                raise AssertionError("Could not find location")
            last_location = self.current_location
            self.current_location = LatLon(
                lat=location["coords"]["latitude"],
                lon=location["coords"]["longitude"],
            )
            if self.token_handler.is_signed_in() and (not self.current_location.is_zero()):
                distance = latlon_distance_meter(last_location, self.current_location)
                from_last_update = time.time() - self.last_update
                if from_last_update > self.ping_delay_max or distance > self.ping_distance_min:
                    self.controller.rider_ping_location(
                        loc=self.current_location,
                        email=self.token_handler.get_email(),
                        trip_id=trip_id,
                    )
                    self.last_update = time.time()
        except Exception as e:
            print("ERROR UPDATE LOCATION", e)
            traceback.print_exc()
