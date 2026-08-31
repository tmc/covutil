import json
import sys


class Greeter:
    def __init__(self, name):
        self.name = name

    def message(self):
        if not self.name:
            return "hello world"
        return f"hello {self.name}"


def main():
    name = sys.argv[1] if len(sys.argv) > 1 else "covutil"
    payload = {"message": Greeter(name).message()}
    print(json.dumps(payload))


if __name__ == "__main__":
    main()
