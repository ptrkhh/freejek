#!/usr/bin/env python3
import os
import sys
import subprocess
from pathlib import Path
from dotenv import load_dotenv
from app.core import setup_logging

setup_logging()
logger = __import__('logging').getLogger(__name__)

def setup_environment():
    load_dotenv()
    
    required_vars = ["POSTGRES_URL", "SUPABASE_URL", "SUPABASE_KEY", "JWT_SECRET"]
    missing = [var for var in required_vars if not os.getenv(var)]
    
    if missing:
        logger.error(f"Missing environment variables: {', '.join(missing)}")
        logger.info("Please check your .env file")
        return False
    
    current_dir = Path(__file__).parent.absolute()
    if str(current_dir) not in sys.path:
        sys.path.insert(0, str(current_dir))
    
    performance_vars = {
        "STREAMLIT_SERVER_HEADLESS": "true",
        "STREAMLIT_BROWSER_GATHER_USAGE_STATS": "false",
        "PYTHONUNBUFFERED": "1"
    }
    
    for key, value in performance_vars.items():
        os.environ[key] = value
    
    logger.info("Environment setup complete")
    return True

def main():
    logger.info("🚀 Starting Freejek...")
    
    if not setup_environment():
        sys.exit(1)
    
    try:
        cmd = [
            sys.executable, "-m", "streamlit", "run", "main.py",
            "--server.address", "0.0.0.0",
            "--server.port", "8501",
            "--server.headless", "true",
            "--browser.gatherUsageStats", "false"
        ]
        
        logger.info("🌐 Launching Streamlit application...")
        subprocess.run(cmd, check=True)
    except subprocess.CalledProcessError as e:
        logger.error(f"Failed to start application: {e}")
        sys.exit(1)
    except KeyboardInterrupt:
        logger.info("Application stopped by user")

if __name__ == "__main__":
    main()