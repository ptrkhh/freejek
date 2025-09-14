import folium
import streamlit as st
from streamlit_folium import st_folium
from ...models import Location

def render_map(center: Location, markers: list = None, width: int = 800, height: int = 400):
    m = folium.Map(location=center.as_list(), zoom_start=15, tiles="OpenStreetMap")
    
    if markers:
        marker_group = folium.FeatureGroup(name="Markers")
        for marker in markers:
            marker_group.add_child(folium.CircleMarker(
                location=marker["location"].as_list(),
                radius=marker.get("radius", 10),
                color=marker.get("color", "blue"),
                fillColor=marker.get("fill_color", "lightblue"),
                popup=marker.get("popup", "Location")
            ))
        m.add_child(marker_group)
    
    return st_folium(m, width=width, height=height, returned_objects=["last_object_clicked"])