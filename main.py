import time
import streamlit as st
from app.ui import session_manager
from app.ui.components import render_map
from app.ui.pages import render_signin_page, render_otp_verification
from app.core import setup_logging

setup_logging()

st.set_page_config(
    page_title="Freejek",
    page_icon="🚗",
    layout="wide",
    initial_sidebar_state="expanded"
)

def main():
    st.title("🚗 FREEJEK - Always Free Ride Sharing")
    
    if not session_manager.is_authenticated():
        if "otp_email" in st.session_state:
            render_otp_verification()
        else:
            render_signin_page()
        return
    
    # Main authenticated interface
    col1, col2 = st.columns([2, 1])
    
    with col1:
        st.subheader("📍 Your Location")
        location_service = session_manager.location_service
        current_location = location_service.get_current_location()
        
        if not current_location.is_zero():
            markers = [{
                "location": current_location,
                "popup": "Your Location",
                "color": "blue",
                "fill_color": "lightblue"
            }]
            render_map(current_location, markers)
        else:
            st.info("📍 Initializing location...")
    
    with col2:
        st.subheader("📍 Location Info")
        if not current_location.is_zero():
            st.write(f"**Latitude:** {current_location.lat:.6f}")
            st.write(f"**Longitude:** {current_location.lon:.6f}")
            st.write(f"**Last Update:** {time.strftime('%H:%M:%S')}")
        else:
            st.write("Location not available")
    
    # Sidebar navigation
    with st.sidebar:
        st.title("📱 Navigation")
        
        st.markdown("### 🚗 Rider Menu")
        
        has_active_trip = False
        
        if has_active_trip:
            if st.button("🚨 Current Trip", use_container_width=True):
                st.switch_page("pages/current_trip.py")
        else:
            if st.button("➕ New Trip", use_container_width=True):
                st.switch_page("pages/new_trip.py")
        
        if st.button("📅 Trip History", use_container_width=True):
            st.switch_page("pages/trip_history.py")
        
        if st.button("⚙️ Settings", use_container_width=True):
            st.info("Settings page coming soon!")
        
        st.markdown("---")
        if st.button("🚪 Logout", type="primary", use_container_width=True):
            session_manager.logout()
            st.success("✅ Logged out successfully")
            st.rerun()
        
        # Status info
        st.markdown("---")
        st.markdown("### 📊 Status")
        if not current_location.is_zero():
            st.write("🟢 Location: Active")
        else:
            st.write("🔴 Location: Inactive")
    


if __name__ == "__main__":
    main()