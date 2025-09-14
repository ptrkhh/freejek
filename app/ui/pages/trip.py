import streamlit as st
from ..session import session_manager
from ..components import render_map
from ...models import Location

def render_new_trip_page():
    st.title("➕ New Trip")
    
    location_service = session_manager.location_service
    current_location = location_service.get_current_location()
    
    col1, col2 = st.columns([2, 1])
    
    with col1:
        st.subheader("📍 Select Pickup & Destination")
        
        markers = [{
            "location": current_location,
            "popup": "Your Location",
            "color": "blue"
        }]
        
        map_data = render_map(current_location, markers)
    
    with col2:
        st.subheader("🚗 Trip Details")
        
        with st.form("trip_form"):
            pickup_address = st.text_input("Pickup Address", value="Current Location")
            destination = st.text_input("Destination Address")
            passenger_count = st.selectbox("Passengers", [1, 2, 3, 4])
            vehicle_class = st.selectbox("Vehicle Class", [1, 2, 3], format_func=lambda x: f"Class {x}")
            special_request = st.text_area("Special Requests", placeholder="Any special instructions...")
            
            if st.form_submit_button("Calculate Fare", type="primary"):
                if destination:
                    # Mock destination location for demo
                    dest_location = Location(lat=current_location.lat + 0.01, lon=current_location.lon + 0.01)
                    fare = session_manager.trip_service.calculate_fare(current_location, dest_location, vehicle_class)
                    st.success(f"Estimated fare: Rp {fare:,}")
                    st.session_state.calculated_fare = fare
                    st.session_state.trip_destination = dest_location
                else:
                    st.error("Please enter destination")
            
            if st.form_submit_button("Book Trip", type="secondary"):
                if "calculated_fare" in st.session_state and destination:
                    # Implementation would create actual trip
                    st.success("Trip booked successfully!")
                    st.switch_page("pages/current_trip.py")
                else:
                    st.error("Please calculate fare first")

def render_current_trip_page():
    st.title("🚨 Current Trip")
    
    # Mock current trip data
    st.info("🔍 Looking for nearby drivers...")
    
    col1, col2 = st.columns([2, 1])
    
    with col1:
        location_service = session_manager.location_service
        current_location = location_service.get_current_location()
        
        markers = [{
            "location": current_location,
            "popup": "Your Location",
            "color": "blue"
        }]
        
        render_map(current_location, markers)
    
    with col2:
        st.subheader("📋 Trip Status")
        st.write("**Status:** Looking for driver")
        st.write("**Fare:** Rp 25,000")
        st.write("**Passengers:** 2")
        
        if st.button("Cancel Trip", type="secondary"):
            st.warning("Trip cancelled")
            st.switch_page("main.py")

def render_trip_history_page():
    st.title("📅 Trip History")
    
    # Mock trip history
    trips = [
        {"date": "2024-01-15", "from": "Home", "to": "Office", "fare": "Rp 25,000", "status": "Completed"},
        {"date": "2024-01-14", "from": "Mall", "to": "Home", "fare": "Rp 30,000", "status": "Completed"},
        {"date": "2024-01-13", "from": "Airport", "to": "Hotel", "fare": "Rp 45,000", "status": "Completed"},
    ]
    
    for trip in trips:
        with st.expander(f"{trip['date']} - {trip['from']} → {trip['to']}"):
            col1, col2, col3 = st.columns(3)
            with col1:
                st.write(f"**Fare:** {trip['fare']}")
            with col2:
                st.write(f"**Status:** {trip['status']}")
            with col3:
                if trip['status'] == 'Completed':
                    st.button("Rate Trip", key=f"rate_{trip['date']}")