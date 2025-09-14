# Freejek - Always Free Ride Sharing

A modern ride-sharing application built with Streamlit and Supabase.

## 🚀 Quick Start

```bash
python start.py
```

## 📁 Project Structure

```
freejek/
├── app/                    # Main application package
│   ├── core/              # Core functionality (config, database)
│   ├── models/            # Data models (Location, Trip, User)
│   ├── services/          # Business logic (Auth, Trip, Location)
│   └── ui/                # User interface components
│       ├── components/    # Reusable UI components
│       ├── pages/         # Page render functions
│       └── session.py     # Session management
├── pages/                 # Streamlit page files
├── main.py               # Main application entry point
├── start.py              # Application startup script
└── requirements.txt      # Dependencies
```

## 🛠️ Setup

1. **Install dependencies:**
   ```bash
   pip install -r requirements.txt
   ```

2. **Configure environment:**
   ```bash
   cp .env.template .env
   ```
   
   Edit `.env` with your configuration:
   - `POSTGRES_URL`: PostgreSQL connection string
   - `SUPABASE_URL`: Supabase project URL
   - `SUPABASE_KEY`: Supabase anon key
   - `JWT_SECRET`: JWT secret key

3. **Run the application:**
   ```bash
   python start.py
   ```

## 🏗️ Architecture

### Core Components

- **Models**: Data structures and database entities
- **Services**: Business logic and operations
- **UI**: User interface components and pages
- **Core**: Configuration and database management

### Key Features

- **Clean Architecture**: Separation of concerns with clear layers
- **Session Management**: Centralized state management
- **Reusable Components**: Modular UI components
- **Service Layer**: Business logic abstraction
- **Configuration Management**: Centralized settings

## 🔧 Development

### Adding New Features

1. **Models**: Add data structures in `app/models/`
2. **Services**: Implement business logic in `app/services/`
3. **UI Components**: Create reusable components in `app/ui/components/`
4. **Pages**: Add page functions in `app/ui/pages/`
5. **Streamlit Pages**: Create page files in `pages/`

### Code Organization

- **Models**: Pure data structures with minimal logic
- **Services**: Stateless business logic classes
- **UI Components**: Reusable Streamlit components
- **Session Manager**: Centralized state and service access

## 📊 Performance Optimizations

- Optimized database connection pooling
- Efficient session state management
- Non-blocking location updates
- Intelligent auto-refresh intervals
- Proper resource cleanup

## 🚀 Deployment

The application is configured for easy deployment with:
- Environment-based configuration
- Optimized Streamlit settings
- Proper error handling
- Resource management