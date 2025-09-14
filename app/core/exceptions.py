class FreejekException(Exception):
    pass

class AuthenticationError(FreejekException):
    pass

class TripError(FreejekException):
    pass

class LocationError(FreejekException):
    pass

class ValidationError(FreejekException):
    pass