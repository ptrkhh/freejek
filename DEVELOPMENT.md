# Development Guide

## 🏗️ Architecture Overview

Freejek follows a clean, layered architecture designed for maintainability and extensibility.

### Core Principles

1. **Separation of Concerns**: Each layer has a specific responsibility
2. **Dependency Injection**: Services are injected through session manager
3. **Single Responsibility**: Each module focuses on one aspect
4. **Loose Coupling**: Layers communicate through well-defined interfaces

### Layer Responsibilities

```
┌─────────────────┐
│   UI Layer      │  ← Streamlit pages and components
├─────────────────┤
│ Service Layer   │  ← Business logic and operations
├─────────────────┤
│  Model Layer    │  ← Data structures and domain logic
├─────────────────┤
│  Core Layer     │  ← Configuration, database, utilities
└─────────────────┘
```

## 📁 Directory Structure

```
app/
├── core/                   # Infrastructure layer
│   ├── config.py          # Application configuration
│   ├── database.py        # Database connection management
│   ├── exceptions.py      # Custom exception classes
│   └── logging.py         # Logging configuration
├── models/                 # Domain models
│   ├── location.py        # Location data structure
│   ├── trip.py           # Trip entity and status
│   └── user.py           # User entities (Rider, Driver)
├── services/              # Business logic layer
│   ├── auth.py           # Authentication operations
│   ├── location.py       # Location services
│   └── trip.py           # Trip management
└── ui/                    # User interface layer
    ├── components/        # Reusable UI components
    │   └── map.py        # Map rendering component
    ├── pages/            # Page render functions
    │   ├── auth.py       # Authentication pages
    │   └── trip.py       # Trip-related pages
    └── session.py        # Session state management
```

## 🔧 Development Workflow

### Adding a New Feature

1. **Define the Model** (if needed)
   ```python
   # app/models/new_feature.py
   from pydantic import BaseModel
   
   class NewFeature(BaseModel):
       id: str
       name: str
   ```

2. **Create the Service**
   ```python
   # app/services/new_feature.py
   from ..models import NewFeature
   
   class NewFeatureService:
       def create_feature(self, name: str) -> NewFeature:
           return NewFeature(id="123", name=name)
   ```

3. **Add to Session Manager**
   ```python
   # app/ui/session.py
   def _init_services(self):
       if "new_feature_service" not in st.session_state:
           st.session_state.new_feature_service = NewFeatureService()
   ```

4. **Create UI Components**
   ```python
   # app/ui/components/new_feature.py
   import streamlit as st
   
   def render_new_feature_form():
       with st.form("new_feature"):
           name = st.text_input("Feature Name")
           if st.form_submit_button("Create"):
               return name
   ```

5. **Build the Page**
   ```python
   # app/ui/pages/new_feature.py
   from ..session import session_manager
   from ..components.new_feature import render_new_feature_form
   
   def render_new_feature_page():
       st.title("New Feature")
       name = render_new_feature_form()
       if name:
           feature = session_manager.new_feature_service.create_feature(name)
           st.success(f"Created: {feature.name}")
   ```

6. **Add Streamlit Page**
   ```python
   # pages/new_feature.py
   from app.ui.pages import render_new_feature_page
   
   render_new_feature_page()
   ```

### Code Style Guidelines

#### Models
- Use Pydantic BaseModel for data validation
- Keep models focused on data structure
- Add computed properties for derived data
- Include domain-specific methods

#### Services
- Keep services stateless
- Use dependency injection for external dependencies
- Handle errors gracefully with custom exceptions
- Focus on single responsibility

#### UI Components
- Make components reusable and composable
- Accept parameters for customization
- Return data when needed
- Keep Streamlit-specific code isolated

#### Pages
- Keep pages thin - delegate to services
- Use components for reusable UI elements
- Handle user interactions
- Manage page-specific state

## 🧪 Testing Strategy

### Unit Tests
```python
# tests/test_services/test_trip.py
from app.services import TripService
from app.models import Location

def test_calculate_fare():
    service = TripService()
    pickup = Location(lat=-6.2088, lon=106.8456)
    dropoff = Location(lat=-6.2188, lon=106.8556)
    
    fare = service.calculate_fare(pickup, dropoff)
    assert fare > 0
```

### Integration Tests
```python
# tests/test_integration/test_trip_flow.py
def test_create_trip_flow():
    # Test complete trip creation workflow
    pass
```

## 🔍 Debugging

### Logging
```python
import logging
logger = logging.getLogger(__name__)

def some_function():
    logger.info("Function called")
    try:
        # operation
        logger.debug("Operation successful")
    except Exception as e:
        logger.error(f"Operation failed: {e}")
```

### Streamlit Debugging
```python
# Use st.write for quick debugging
st.write("Debug info:", some_variable)

# Use st.exception for error details
try:
    risky_operation()
except Exception as e:
    st.exception(e)
```

## 📊 Performance Considerations

### Database
- Use connection pooling (configured in `core/database.py`)
- Use context managers for sessions
- Avoid N+1 queries

### Streamlit
- Use `@st.cache_data` for expensive computations
- Minimize session state usage
- Use `st.rerun()` sparingly

### Location Services
- Implement timeouts for location requests
- Cache location data when appropriate
- Use background threads for non-blocking updates

## 🚀 Deployment

### Environment Setup
1. Copy `.env.template` to `.env`
2. Configure all required environment variables
3. Install dependencies: `pip install -r requirements.txt`

### Production Considerations
- Set appropriate log levels
- Configure database connection limits
- Use environment-specific configurations
- Monitor resource usage

## 🤝 Contributing

1. Follow the established architecture patterns
2. Write tests for new functionality
3. Update documentation for new features
4. Use consistent naming conventions
5. Keep functions and classes focused and small