type User = {
  name: string;
  active: boolean;
};

export async function loadUser(id: number): Promise<User> {
  const response = await fetch(`/users/${id}`);
  if (!response.ok) {
    throw new Error("user lookup failed");
  }
  return await response.json() as User;
}

export class Greeter {
  constructor(private readonly user: User) {}

  message(): string {
    return `hello ${this.user.name}`;
  }
}

const user: User = { name: "covutil", active: true };
new Greeter(user).message();
