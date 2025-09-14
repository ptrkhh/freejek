import streamlit as st
from ..session import session_manager

def render_signin_page():
    st.title("🔑 Sign In")
    
    with st.form("signin_form"):
        email = st.text_input("Email")
        col1, col2 = st.columns(2)
        
        with col1:
            if st.form_submit_button("Request OTP", type="primary"):
                if email:
                    if session_manager.auth_service.rider_request_otp(email):
                        st.success("OTP sent to your email!")
                        st.session_state.otp_email = email
                    else:
                        st.error("Failed to send OTP")
                else:
                    st.error("Please enter your email")
        
        with col2:
            if st.form_submit_button("Sign Up"):
                st.switch_page("pages/signup.py")

def render_otp_verification():
    if "otp_email" not in st.session_state:
        st.error("Please request OTP first")
        return
    
    st.title("📱 Verify OTP")
    st.write(f"Enter the OTP sent to {st.session_state.otp_email}")
    
    with st.form("otp_form"):
        otp = st.text_input("OTP Code", max_chars=6)
        password = st.text_input("Set Password", type="password")
        
        if st.form_submit_button("Verify & Sign In", type="primary"):
            if otp and password:
                access_token, refresh_token = session_manager.auth_service.rider_verify_otp(
                    st.session_state.otp_email, otp, password
                )
                if access_token:
                    session_manager.login(st.session_state.otp_email, access_token, refresh_token)
                    st.success("Successfully signed in!")
                    st.rerun()
                else:
                    st.error("Invalid OTP or verification failed")
            else:
                st.error("Please enter both OTP and password")

def render_signup_page():
    st.title("➕ Sign Up")
    
    with st.form("signup_form"):
        email = st.text_input("Email")
        
        if st.form_submit_button("Sign Up", type="primary"):
            if email:
                if session_manager.auth_service.rider_signup(email):
                    st.success("Account created! You can now sign in.")
                    st.switch_page("pages/signin.py")
                else:
                    st.error("Email already exists or signup failed")
            else:
                st.error("Please enter your email")