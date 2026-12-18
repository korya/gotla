"""Independent counts for the finite-space blueprint. No checker output is input."""

from functools import lru_cache
from itertools import combinations_with_replacement, product


def check_intervals():
    """Compare the proposed iterator bounds with every small rectangle and sum range."""
    cases = 0
    for a, b, c, d, low, high in product(range(-3, 4), repeat=6):
        full = [
            (x, y)
            for x in range(a, b + 1)
            for y in range(c, d + 1)
            if low <= x + y <= high
        ]
        narrowed = [
            (x, y)
            for x in range(max(a, low - d), min(b, high - c) + 1)
            for y in range(max(c, low - x), min(d, high - x) + 1)
        ]
        if full != narrowed:
            raise ValueError((a, b, c, d, low, high))
        cases += 1
    return cases


@lru_cache(None)
def partitions(total, parts):
    """Count positive unordered partitions by whether the smallest part is one."""
    if total == 0:
        return int(parts == 0)
    if total < 0 or parts <= 0:
        return 0
    return partitions(total - 1, parts - 1) + partitions(total - parts, parts)


def solutions(total, parts):
    # For at least two parts, only the last one can exceed half the total.
    count = 0
    prefixes = 1  # Empty root.
    previous = ()
    answers = []
    for prefix in combinations_with_replacement(range(1, total // 2 + 1), parts - 1):
        last = total - sum(prefix)
        if last < prefix[-1]:
            continue
        weights = prefix + (last,)
        count += 1
        # Lexicographic order keeps all tuples with a given prefix together.
        for i, weight in enumerate(weights):
            if not previous or previous[i] != weight:
                prefixes += parts - i
                break
        previous = weights
        # Each weight goes on the left, stays off, or goes on the right.
        # Bit i represents signed difference i minus the sum so far.
        bits = 1
        for weight in weights:
            bits |= (bits << weight) | (bits << (2 * weight))
        if bits == (1 << (2 * total + 1)) - 1:
            answers.append(weights)
    if count != partitions(total, parts):
        raise ValueError("partition counts disagree")
    return count, prefixes, answers


def main():
    print("Interval comparisons", check_intervals())
    for bound in (100, 1000, 3000):
        print("CoffeeCan", bound, sum(n + 1 for n in range(1, bound + 1)))
    for total, parts in ((4, 2), (13, 3), (40, 4), (121, 5)):
        count, prefixes, answers = solutions(total, parts)
        print("CarTalk", total, parts, "leaves", count, "prefixes", prefixes, answers)


if __name__ == "__main__":
    main()
